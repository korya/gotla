package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const textDefs = `Keep(c) == c # "b"
Filter(q,P(_)) == SelectSeq(q,P)
Cat(Op(_,_),a,b) == Op(a,b)
RECURSIVE Fold(_,_)
Fold(F(_),n) == IF n=0 THEN "" ELSE Fold(F,n-1) \o F(n)
Digit(k) == ToString(k)
`

// Each expression is an independent oracle, also run through both workers.
// The numbered families keep the same cases usable in the TLC comparison.
var textCases = map[string][]string{
	"concat": {
		`"a" \o "b" = "ab"`,
		`"a" \circ "b" = "ab"`,
		`Cat(\o,"a","b") = "ab"`,
		`Cat(\circ,"a","b") = "ab"`,
		`"" \o "" = ""`,
		`"" \o "a" = "a"`,
		`"a" \o "" = "a"`,
		`"a" \o "b" \circ "c" = "abc"`,
		`"a" \circ ("b" \o "c") = "abc"`,
		`("a" \o "b") \o ("c" \o "d") = "abcd"`,
		`"n" \o ToString(x) = <<"n0","n1","n2">>[x+1]`,
		`ToString(x) \o ToString(x) = <<"00","11","22">>[x+1]`,
		`(IF x=0 THEN "" ELSE "x") \o "!" = IF x=0 THEN "!" ELSE "x!"`,
		`LET Add(s) == s \o s IN Add("z") \o Add("a") = "zzaa"`,
	},
	"mixed": {
		`<<1>> \o "ab" = <<1,"a","b">>`,
		`<<>> \o "x" = <<"x">>`,
		`<<1>> \o "" = <<1>>`,
		`Append(<<1>>,"ab") = <<1,"ab">>`,
		`Append(<<>>,"") = <<"">>`,
		`<<<<"a">>>> \o "b" = <<<<"a">>,"b">>`,
		`[i \in 1..2 |-> i] \o "ab" = <<1,2,"a","b">>`,
		`<<1>> \o "ab" \o <<2>> = <<1,"a","b",2>>`,
		`<<>> \o ("a" \o "b") = <<"a","b">>`,
		`Len((IF x=0 THEN "x" ELSE <<"x">>) \o "ab" \o "c") = 4`,
	},
	"ends": {
		`Len("") = 0`, `Len("a") = 1`, `Len("aaa") = 3`, `Len("éa") = 2`,
		`Head("a") = "a"`, `Head("éa") = "é"`, `Head("abc") = "a"`, `Head(Tail("abc")) = "b"`,
		`Tail("a") = ""`, `Tail("éa") = "a"`, `Tail("bbb") = "bb"`, `Tail("x" \o ToString(x)) = ToString(x)`,
	},
	"extract": {
		`Append("a","bc") = "abc"`, `Append("","z") = "z"`, `Append("x","") = "x"`, `Append("","") = ""`,
		`Append("0",ToString(x)) = <<"00","01","02">>[x+1]`,
		`SubSeq("abc",1,3) = "abc"`, `SubSeq("abc",2,2) = "b"`, `SubSeq("abc",1,2) = "ab"`,
		`SubSeq("abc",2,3) = "bc"`, `SubSeq("aéb",2,2) = "é"`, `SubSeq("aéb",2,3) = "éb"`,
		`SubSeq("a" \o "b",1,1) \o SubSeq("ab",2,2) = "ab"`,
	},
	"filter": {
		`SelectSeq("abc",Keep) = <<"a","c">>`,
		`SelectSeq("aba",Keep) = <<"a","a">>`,
		`SelectSeq("",Keep) = <<>>`,
		`SelectSeq("",IsFiniteSet) = <<>>`,
		`SelectSeq("bbb",Keep) = <<>>`,
		`SelectSeq("aé",LAMBDA c:TRUE) = <<"a","é">>`,
		`Filter("abcd",Keep) = <<"a","c","d">>`,
		`Filter("012",LAMBDA c:c=ToString(x)) = <<ToString(x)>>`,
		`SelectSeq("abc",LAMBDA c:Len(SelectSeq(c,Keep))=1) = <<"a","c">>`,
		`\A k \in {"a","b"}: SelectSeq("ab",LAMBDA c:c=k) = <<k>>`,
	},
	"bounds": {
		`SubSeq("",1,0)=""`, `SubSeq("abc",6,2)=""`, `SubSeq("abc",-1,-2)=""`,
		`IF FALSE THEN Head("")="x" ELSE TRUE`, `TRUE \/ Tail("")="x"`,
	},
	"fidelity": {
		`"a " \o " b" = "a  b"`, `"a" \o "\n" = "a\n"`, `Head("\t ") = "\t"`,
		`"a" \o "\\" = "a\\"`, `"a" \o "\"" = "a\""`, `"é" \o "é" = "éé"`,
		`Len("é") = 2`, `"e" \o "́" # "é"`, `Tail("😀a")="a"`, `Len("😀")=1`,
	},
	"identity": {
		`Cardinality({"x" \o "y","xy"})=1`,
		`LET T == STRING IN "a" \in T`,
		`LET T == STRING IN (<<"a">> \in Seq(T))`,
		`\A s \in {"a","b"}: (s \o ToString(x)) \in STRING`,
		`("a" \o "b") \in STRING`, `("a" \o "b") \in Seq(STRING)`,
		`{"ab","a" \o "b"} \subseteq STRING`, `[key |-> "a" \o "b"] \in [key: STRING]`,
		`("a" \o "b") \in Seq({"a","b"})`, `("a" \o "b") \notin Seq({"a"})`,
		`[key |-> "a" \o "b"].key = "ab"`,
		`[s \in {"ab"} |-> s]["a" \o "b"]="ab"`,
		`[s \in {"a" \o "b"} |-> s]["ab"]="ab"`,
		`[key |-> "a" \o "b"] = [key |-> "ab"]`,
		`{<<"a" \o "b">>} = {<<"ab">>}`,
		`{"prefix" \o ToString(k): k \in 0..2} = {"prefix0","prefix1","prefix2"}`,
		`"n" \o ToString(x) \in {"n0","n1","n2"}`,
	},
	"recursion": {
		`Fold(Digit,0)=""`, `Fold(Digit,1)="1"`, `Fold(Digit,3)="123"`,
		`Fold(LAMBDA k:"a",3)="aaa"`,
		`Fold(LAMBDA k:ToString(k+x),2)= <<"12","23","34">>[x+1]`,
		`Fold(LAMBDA k:Fold(Digit,k),3)="112123"`,
		`Fold(LAMBDA k:Head(""),0)=""`,
		`LET F(i)==ToString(i) \o "!" IN Fold(F,2)="1!2!"`,
		`SelectSeq(Fold(Digit,3),LAMBDA c:c#"2")= <<"1","3">>`,
		`Fold(LAMBDA k:SubSeq("xyz",k,k),3)="xyz"`,
	},
}

var textErrors = []string{
	`1 \in STRING`, `FALSE \in STRING`, `<<>> \in STRING`,
	`Head("")`, `Tail("")`, `SubSeq("abc",0,1)`, `SubSeq("abc",2,4)`, `SubSeq("",1,1)`,
	`SubSeq("abc",-1,1)`, `SubSeq("abc","1",2)`, `SubSeq("abc",1,FALSE)`,
	`"a" \o <<>>`, `"" \o <<"a">>`, `Append("a",1)`, `Append("a",<<>>)`,
	`SelectSeq("a",IsFiniteSet)`, `SelectSeq("a",LAMBDA c:1)`, `SelectSeq("a",LAMBDA c:Head(""))`,
	`Fold(LAMBDA k:Head(""),1)`,
}

func testTextTranslation(t *testing.T, p *projectCLI) {
	const name = "BuildText.tla"
	data, err := os.ReadFile("../../testdata/pluscal/workflows/" + name)
	if err != nil {
		t.Fatal(err)
	}
	p.write(name, string(data))
	p.write("BuildText.cfg", "SPECIFICATION Spec\nINVARIANT OK\n")
	path := p.path(name)
	p.translate(t, name, 1, "needs translation", "--check")
	if r := p.run(3, "check", path); r.Kind != "missing-translation" {
		t.Fatal(r)
	}
	saved := p.translateAndSave(t, name, string(data))
	saved = strings.Replace(saved, "====", `OK == pc="Done" => <<"a","b","c">> = result
====`, 1)
	check := func(code int, stale bool) {
		p.run(0, "validate", path)
		r := p.run(code, "check", path, "--config", p.path("BuildText.cfg"))
		if len(r.Translations) != 1 || r.Translations[0].Source != "saved-tla" || (r.Translations[0].Algorithm == "mismatch") != stale || code == 1 && r.Property != "OK" {
			t.Fatal(r)
		}
	}
	p.write(name, saved)
	check(0, false)
	format, _ := formatHelpers(t, p)
	format(0, "", name, "--write")
	p.translate(t, name, 0, "", "--check")
	check(0, false)
	p.write(name, strings.Replace(saved, `"bc"`, `"bd"`, 1))
	check(0, true)
	cmd := exec.CommandContext(t.Context(), p.binary, "check", path)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "Algorithm checksum mismatch") {
		t.Fatal(string(out), err)
	}
	p.translate(t, name, 2, "--replace", "--write")
	p.translate(t, name, 0, "", "--write", "--replace")
	check(1, false)
}

func testTextAuthoring(t *testing.T, p *projectCLI) {
	path := p.path("TextCycle.tla")
	p.run(0, "validate", path)
	if r := p.run(0, "check", path); !r.Exhaustive || r.Count != 3 || len(r.Completed) != 3 {
		t.Fatal(r)
	}
	format, assertFile := formatHelpers(t, p)
	crlf := func(file string) string {
		data, err := os.ReadFile("../../testdata/format/TextEscape." + file + ".tla")
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n", "\r\n")
	}
	p.write("TextEscape.tla", crlf("wrapped.input"))
	format(0, "", "TextEscape.tla", "--write")
	assertFile("TextEscape.tla", crlf("expected"))
	format(0, "", "TextEscape.tla", "--check")
	for _, tc := range []struct{ expr, kind string }{
		{`"a" \o`, "syntax-error"},
		{`Append("a")`, "semantic-error"},
		{`SelectSeq("a",Missing)`, "semantic-error"},
	} {
		src := "---- MODULE InvalidText ----\nEXTENDS Sequences\nBad == " + tc.expr + "\n====\n"
		p.write("InvalidText.tla", src)
		for _, cmd := range []string{"check", "validate"} {
			r := p.run(3, cmd, p.path("InvalidText.tla"))
			if r.Kind != tc.kind || r.Line == 0 {
				t.Fatal(r)
			}
		}
		if tc.kind == "syntax-error" {
			format(3, "expected identifier", "InvalidText.tla", "--write")
			assertFile("InvalidText.tla", src)
		}
	}
}

func testStringSequences(t *testing.T,
	project func(*testing.T, string, string) *projectCLI,
	run func(*testing.T, *projectCLI, int, ...string) (string, string),
	check func(*testing.T, *projectCLI, int, ...string) observation,
) {
	const textCycle = `VARIABLE x
Init == x="a"
Next == x'=IF Len(x)=3 THEN Head(x) ELSE x \o "b"
`
	for _, tc := range []struct {
		name, src, cfg string
		exit, count    int
		property       string
	}{
		{"tuple view", `VARIABLE x
Init == x="a"
Next == x'=IF x="a" THEN "b" ELSE "a"
V == <<"a">> = x
Check == x \in {<<"a">>,<<"b">>}`, "VIEW V\nINVARIANT Check", 0, 2, ""},
		{"tuple symmetry", `CONSTANT A
VARIABLES x,y
Init == x \in A /\ y="a"
Next == x' \in A /\ y'=IF y="a" THEN "b" ELSE "a"
Sym == Permutations(A)
Check == y \in {<<"a">>,<<"b">>}`, "CONSTANT A = {a,b}\nSYMMETRY Sym\nINVARIANT Check", 0, 2, ""},
		{"tuple deadlock", `VARIABLE x
Init == x="a"
Next == <<"a">> = x /\ x'="b"`, "", 1, 0, "deadlock"},
		// A gotla-only control. Pinned TLC cannot check this composition.
		{"tuple composition", `VARIABLE x
Init == x = "a"
Left == x'="b"
Right == <<"b">> = x /\ x'="a"
Next == Left \cdot Right
Check == <<"a">> = x`, "INVARIANT Check", 0, 1, ""},
		{"tuple fair progress", `VARIABLE x
Init == x="a"
Next == x'=IF x="a" THEN "b" ELSE "a"
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Check == []<>(<<"b">> = x)`, "SPECIFICATION Spec\nPROPERTY Check", 0, 2, ""},
		{"tuple fair stutter", `VARIABLE x
Init == x = <<<<"a">>>>
Next == x' = <<"a">>
Spec == Init /\ [][Next]_x /\ WF_x(Next)
Check == <>FALSE`, "SPECIFICATION Spec\nPROPERTY Check", 1, 0, "Check"},
		{"tuple known successor", `VARIABLE x
Init == x="a"
Next == x'=IF x="a" THEN "b" ELSE "a"
Check == [][<<"b">> = x']_x`, "PROPERTY Check", 1, 0, "Check"},
		{"cycle", textCycle + `Valid == Len(x) <= 3`, "INVARIANT Valid", 0, 3, ""},
		{"duplicate states", `VARIABLE x
Init == x="ab" \/ x=("a" \o "b")
Next == UNCHANGED x`, "", 0, 1, ""},
		{"view", cycle + `V == "v" \o ToString(x%2)`, "VIEW V", 0, 2, ""},
		{"postcondition", cycle + `Done == "n" \o ToString(TLCGet("distinct")) = "n3"`, "POSTCONDITION Done", 0, 3, ""},
		{"fair loop", textCycle + `Spec == Init /\ [][Next]_x /\ WF_x(Next)
Live == []<>(x="a" \o "b")`, "SPECIFICATION Spec\nPROPERTY Live", 0, 3, ""},
		{"missing progress", textCycle + `Live == <>(x="a" \o "c")`, "PROPERTY Live", 1, 0, "Live"},
		{"action on known state", textCycle + `Grow == [][Len(x')>Len(x)]_x`, "PROPERTY Grow", 1, 0, "Grow"},
		{"deadlock", `VARIABLE x
Init == x=""
Next == Len(x)<2 /\ x'=Append(x,"a")`, "", 1, 0, "deadlock"},
		{"symmetry", `CONSTANT A
VARIABLES x,y
Init == x \in A /\ y="a"
Next == x' \in A /\ y'=IF Len(y)=2 THEN Head(y) ELSE y \o "b"
Sym == Permutations(A)
OK == y \in {"a","ab"}`, "CONSTANT A = {a,b}\nSYMMETRY Sym\nINVARIANT OK", 0, 2, ""},
		{"primed capture", cycle + `Safe == [][SelectSeq("012",LAMBDA k:k=ToString(x'))= <<ToString(x')>>]_x`, "PROPERTY Safe", 0, 3, ""},
	} {
		t.Run("text search "+tc.name, func(t *testing.T) {
			c := project(t, tc.src, tc.cfg)
			if strings.HasPrefix(tc.cfg, "SPECIFICATION ") {
				c.write("Probe.cfg", tc.cfg+"\n")
			}
			got := check(t, c, tc.exit)
			if tc.exit == 0 && int(got.Count) != tc.count || tc.exit == 1 && (got.Trace == nil || got.Property != tc.property) {
				t.Fatal(got)
			}
			if tc.name == "tuple fair stutter" && (got.Trace.Loop != 2 || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != `<<"a">>`) {
				t.Fatal(got.Trace)
			}
			if tc.name == "tuple known successor" && (len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != `"a"`) {
				t.Fatal(got.Trace)
			}
			if tc.name == "tuple deadlock" && (len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != `"b"`) {
				t.Fatal(got.Trace)
			}
			if tc.name == "missing progress" && got.Trace.Loop == 0 {
				t.Fatal(got)
			}
			if tc.name == "action on known state" && (len(got.Trace.States) != 4 || got.Trace.States[3]["x"] != `"a"`) {
				t.Fatal(got)
			}
			if tc.name == "deadlock" && (len(got.Trace.States) != 3 || got.Trace.States[2]["x"] != `"aa"`) {
				t.Fatal(got)
			}
		})
	}
	t.Run("text alias", func(t *testing.T) {
		got := check(t, project(t, textCycle+`OK == Len(x)<3
Show == [label |-> "id:" \o x]`, "INVARIANT OK\nALIAS Show"), 1)
		if got.Trace == nil || len(got.Trace.States) != 3 || len(got.Trace.Aliases) != 3 || got.Trace.States[2]["x"] != `"abb"` || got.Trace.Aliases[2]["label"] != `"id:abb"` {
			t.Fatal(got)
		}
	})
	for _, tc := range []struct {
		name, expr string
		exit       int
		events     []string
	}{
		{"left to right", `Print(1,"a") \o Print(2,"b") \o Print(3,"c") = "abc"`, 0, []string{`1  "a"`, `2  "b"`, `3  "c"`}},
		{"repeated", `PrintT("a" \o "b") /\ PrintT(Append("a","b"))`, 0, []string{`"ab"`, `"ab"`}},
		{"stop on bad suffix", `"a" \o Print(1,1) \o Print(2,"b") = "ab"`, 3, []string{"1  1"}},
		{"bad first", `1 \o Print(1,"b") \o "c" = "abc"`, 3, nil},
		{"tuple order", `<<>> \o Print(1,"xy") \o Print(2,<<3>>) = <<"x","y",3>>`, 0, []string{`1  "xy"`, `2  <<3>>`}},
		{"empty filter", `SelectSeq("",LAMBDA c:PrintT(c))= <<>>`, 0, nil},
		{"predicate once", `SelectSeq("aba",LAMBDA c:PrintT(c) /\ c#"a")= <<"b">>`, 0, []string{`"a"`, `"b"`, `"a"`}},
		{"escaping", `PrintT("a" \o "\"\\")`, 0, []string{`"a\"\\"`}},
		{"extract effects", `SubSeq(Print(1,"abc"),Print(2,1),Print(3,2))="ab"`, 0, []string{`1  "abc"`, "2  1", "3  2"}},
		{"lazy branch", `IF TRUE THEN TRUE ELSE PrintT("x" \o "y")`, 0, nil},
	} {
		t.Run("text events "+tc.name, func(t *testing.T) {
			c := project(t, "ASSUME "+tc.expr+"\n"+cycle, "")
			got := check(t, c, tc.exit)
			if !slices.Equal(got.Values, tc.events) {
				t.Fatalf("%q want %q", got.Values, tc.events)
			}
		})
	}
	t.Run("text output budget", func(t *testing.T) {
		// The JSON wire limit includes both rounds of escaping.
		c := project(t, `VARIABLE x
Init == x=0
Next == x'=x+1
Log == PrintT(ToString(x) \o "`+strings.Repeat(`\"`, 512)+`")`, "INVARIANT Log")
		got := check(t, c, 2)
		raw, err := json.Marshal(got.Values)
		if err != nil || got.Cause != "output-limit" || len(raw) > 8<<20 || len(raw) < (8<<20)-4096 || got.Trace != nil {
			t.Fatal(len(raw), got.Result, err)
		}
		for j, v := range got.Values {
			if v != strconv.Quote(strconv.Itoa(j)+strings.Repeat(`"`, 512)) {
				t.Fatalf("event %d", j)
			}
		}
	})
	t.Run("text output file collision", func(t *testing.T) {
		c := project(t, cycle+`Log == PrintT("state" \o ToString(x))`, "INVARIANT Log")
		if r := check(t, c, 4, "--output", c.path("Probe.tla")); r.Cause != "write" || len(r.Values) > 0 {
			t.Fatal(r)
		}
	})
	t.Run("text model value", func(t *testing.T) {
		c := project(t, `CONSTANT Token
`+cycle+`OK == Token \notin STRING /\ Append(<<Token>>,"ab")= <<Token,"ab">>`, "CONSTANT Token = Token\nINVARIANT OK")
		if r := check(t, c, 0); r.Count != 3 {
			t.Fatal(r)
		}
	})
	t.Run("text storage limit", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x="x"
Next == x'=x \o x`, "")
		if got := check(t, c, 2); got.Cause != "unsupported:generated string storage" || got.Trace != nil {
			t.Fatal(got)
		}
	})
	t.Run("text long chain", func(t *testing.T) {
		c := project(t, `VARIABLE x
Init == x=1000
Next == x'=1000+((x-999)%4096)
OK == (ToString(x)`+strings.Repeat(` \o "x"`, 191)+`) = ToString(x) \o "`+strings.Repeat("x", 191)+`"`, "INVARIANT OK")
		if got := check(t, c, 0); got.Count != 4096 {
			t.Fatal(got)
		}
	})
	for family, cases := range textCases {
		t.Run("text wrong "+family, func(t *testing.T) {
			c := project(t, cycle+textDefs+"OK == x # 1 \\/ ~("+cases[0]+")", "INVARIANT OK")
			if got := check(t, c, 1); got.Property != "OK" || got.Trace == nil || len(got.Trace.States) != 2 || got.Trace.States[1]["x"] != "1" {
				t.Fatal(got)
			}
		})
		for index, condition := range cases {
			t.Run("text "+family+"/"+strconv.Itoa(index+1), func(t *testing.T) {
				c := project(t, cycle+textDefs+"OK == "+condition, "INVARIANT OK")
				c.run(0, "validate", c.path("Probe.tla"))
				if r := check(t, c, 0); r.Count != 3 || len(r.Completed) != 2 {
					t.Fatal(r)
				}
				out, diag := run(t, c, 0)
				if !strings.Contains(out, "3 distinct states") || diag != "" {
					t.Fatal(out, diag)
				}
				format, _ := formatHelpers(t, c)
				format(0, "", "Probe.tla", "--write")
				format(0, "", "Probe.tla", "--check")
				c.run(0, "validate", c.path("Probe.tla"))
				if r := check(t, c, 0); r.Count != 3 {
					t.Fatal(r)
				}
			})
		}
	}
	for _, expr := range textErrors {
		t.Run("text invalid "+expr, func(t *testing.T) {
			c := project(t, cycle+textDefs+"OK == PrintT("+expr+")", "INVARIANT OK")
			c.run(0, "validate", c.path("Probe.tla"))
			got := check(t, c, 3)
			if got.Kind != "evaluation" || got.Line == 0 || got.Column == 0 || got.Trace != nil || len(got.Values) != 0 {
				t.Fatal(got)
			}
		})
	}
}
