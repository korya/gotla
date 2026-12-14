package sany

import (
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

const validXML = `<modules><RootModule>M</RootModule><context><entry><UserDefinedOpKind><location><filename>M</filename><column><begin>1</begin></column><line><begin>3</begin></line></location><level>1</level><arity>0</arity><uniquename>Init</uniquename></UserDefinedOpKind></entry></context></modules>`

func TestSANY(t *testing.T) {
	const log = "Semantic processing of module M\n"
	if Check("M", record.Capture{Stdout: log}, "") != nil {
		t.Fatal("valid result rejected")
	}
	for _, raw := range []record.Capture{{}, {Stdout: log, Stderr: "Semantic errors:\n*** Errors: 1"}, {Stdout: log, Exit: 255}, {Failure: "timeout"}, {Stdout: "Semantic processing of module Model\n"}} {
		if Check("M", raw, "") == nil {
			t.Fatal(raw)
		}
	}
	facts := record.FrontFacts{Symbol: record.SymbolFact{Name: "Init", Level: 1, Arity: 0, Line: 3, Column: 1}}
	if err := Export("M", record.Capture{Stdout: validXML}, facts); err != nil {
		t.Fatal(err)
	}
	for _, xml := range []string{"", validXML[:50], "<modules/>", validXML + "junk"} {
		if Export("M", record.Capture{Stdout: xml}, facts) == nil {
			t.Fatal("invalid XML accepted")
		}
	}
	facts.Symbol.Arity = 2
	if Export("M", record.Capture{Stdout: validXML}, facts) == nil {
		t.Fatal("changed arity accepted")
	}
}

func BenchmarkSANY(b *testing.B) {
	facts := record.FrontFacts{Symbol: record.SymbolFact{Name: "Init", Level: 1, Arity: 0, Line: 3, Column: 1}}
	for b.Loop() {
		if e := Export("M", record.Capture{Stdout: validXML}, facts); e != nil {
			b.Fatal(e)
		}
	}
}
