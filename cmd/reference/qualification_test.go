package main

import (
	"archive/zip"
	"bytes"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/adapter"
	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/record"
)

// The reviewer supplies these pins from outside the collection directories.
// Nothing in a regenerated report is a trust anchor.
type evidence struct {
	Revision, CandidateSHA256 string
	Archive, ArchiveSHA256    string
	Snapshot                  string
	Files                     map[string]string
	Verify, Accept, Measure   runPin
	SecondaryGapReason        string
}

type runPin struct{ Dir, SHA256 string }

func matches(path, want string) bool {
	got, err := fileDigest(path)
	return err == nil && got == want
}

func (p runPin) check(file, inputs string, streams []string) error {
	path := filepath.Join(p.Dir, "receipt.json")
	if !matches(path, p.SHA256) {
		return errors.New("missing or untrusted receipt")
	}
	var stored record.Receipt
	if err := corpus.Read(path, &stored); err != nil {
		return err
	}
	source, err := fileDigest(filepath.Join(p.Dir, file))
	if err != nil {
		return err
	}
	actual, err := makeReceipt(p.Dir, source, inputs, filepath.Base(p.Dir), streams)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actual, stored) {
		return errors.New("run, inputs or captures changed")
	}
	return nil
}

func (e evidence) checkArchive() ([]byte, error) {
	if !matches(e.Archive, e.ArchiveSHA256) {
		return nil, errors.New("archive checksum mismatch")
	}
	z, err := zip.OpenReader(e.Archive)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "gotla" || !z.File[0].Mode().IsRegular() || z.File[0].Mode()&0111 == 0 {
		return nil, errors.New("expected one executable named gotla")
	}
	f, err := z.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if record.Digest(data) != e.CandidateSHA256 {
		return nil, errors.New("packaged executable differs from candidate")
	}
	return data, nil
}

// Bind the reviewed commit to the packaged executable, even if the report
// is being replayed from a more recent checkout.
func (e evidence) checkBuildInfo(data []byte, version string) error {
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return err
	}
	settings := map[string]string{}
	for _, item := range info.Settings {
		settings[item.Key] = item.Value
	}
	if len(e.Revision) != 40 || settings["vcs.revision"] != e.Revision || settings["vcs.modified"] != "false" ||
		settings["GOOS"] != "darwin" || settings["GOARCH"] != "arm64" || info.GoVersion != version || info.Path != "github.com/korya/gotla/cmd/gotla" {
		return errors.New("unexpected candidate revision, target or toolchain")
	}
	return nil
}

type frozen struct {
	cases    []record.Case
	expected map[string]record.Expectation
	tools    []record.Tool
}

func (e evidence) freeze() (f frozen, err error) {
	var pub, priv corpus.Manifest
	for name, to := range map[string]any{"public.json": &pub, "expected.json": &f.expected, "private.json": &priv, "tools.json": &f.tools} {
		path := filepath.Join(e.Snapshot, name)
		if !matches(path, e.Files[name]) {
			return f, errors.New("untrusted snapshot")
		}
		if err = corpus.Read(path, to); err != nil {
			return f, err
		}
	}
	pub.Expected = f.expected
	f.cases, err = pub.Resolve()
	if err != nil || len(f.cases) != corpus.PublicCases {
		return f, errors.New("invalid public snapshot")
	}
	more, err := priv.Resolve()
	if err != nil || len(more) != 2 {
		return f, errors.New("invalid private snapshot")
	}
	for _, c := range more {
		f.expected[c.ID] = priv.Expected[c.ID]
	}
	f.cases = append(f.cases, more...)
	return f, nil
}

func (f frozen) workloadPins() map[string]string {
	pins := map[string]string{}
	for _, c := range f.cases {
		if c.Workload {
			pins[c.ID] = c.Identity()
		}
	}
	return pins
}

func (f frozen) checkRequests(r record.Run) error {
	cases := slices.Clone(f.cases)
	if r.Mode == "measure" {
		cases = slices.DeleteFunc(cases, func(c record.Case) bool { return !c.Workload })
	}
	if len(cases) != len(r.Cases) {
		return errors.New("case count changed")
	}
	for i, c := range r.Cases {
		// The directive bytes are stored with the run. Check their hash against
		// the independent configuration pin before including them in the request.
		cases[i].Directives = c.Directives
		if _, err := adapter.ConfiguredChecks(cases[i]); err != nil {
			return err
		}
	}
	if requestDigest(cases, f.expected) != requestDigest(r.Cases, r.Expected) {
		return errors.New("requested cases or expectations changed")
	}
	return nil
}

func (f frozen) checkTools(r record.Run, candidate string) error {
	seen := map[string]bool{}
	for _, pin := range f.tools {
		got := r.Tools[pin.Name]
		if seen[pin.Name] || got.Path == "" || pin.SHA256 == "" || pin.Version == "" || !strings.HasSuffix(got.Path, string(filepath.Separator)+pin.Path) {
			return errors.New("missing or duplicate reference pin")
		}
		got.Path = pin.Path
		if got != pin {
			return errors.New("reference version or digest changed")
		}
		seen[pin.Name] = true
	}
	if len(seen) != 4 || !seen["java"] || !seen["tlc"] || !seen["manyan"] || !seen["everystate"] {
		return errors.New("incomplete reference pins")
	}
	if r.Mode == "measure" {
		tool := r.Tools["gotla"]
		if tool.Name != "gotla" || tool.SHA256 != candidate || len(candidate) != 64 || tool.Version != candidate[:12] || tool.Path == "" {
			return errors.New("missing or changed candidate")
		}
		seen["gotla"] = true
	}
	if len(r.Tools) != len(seen) {
		return errors.New("unexpected tool")
	}
	return nil
}

func checkSchedule(r record.Run) error {
	rounds := 2
	if r.Mode == "measure" {
		rounds = 5
	}
	order := toolNames(r)
	if len(r.Trials) != rounds*len(r.Cases)*len(order) {
		return errors.New("incomplete schedule")
	}
	n := 0
	for round := 1; round <= rounds; round++ {
		for _, c := range r.Cases {
			for i := range order {
				t := r.Trials[n]
				n++
				if t.CaseID != c.ID || t.Round != round || t.Tool != order[(i+round-1)%len(order)] || t.Identity != c.Identity() {
					return errors.New("trial order or identity changed")
				}
			}
		}
	}
	return nil
}

func (e evidence) replayRun(p runPin, mode string, f frozen) (out report, err error) {
	r := &out.Run
	if err = corpus.Read(filepath.Join(p.Dir, "run.json"), r); err != nil {
		return out, err
	}
	if r.Mode != mode || r.Version != record.Schema || r.Suite != "full" || r.Revision != e.Revision || r.Host == "" || r.Go == "" || r.Started == "" {
		return out, errors.New("wrong run metadata")
	}
	if err = f.checkRequests(*r); err != nil {
		return out, err
	}
	if err = f.checkTools(*r, e.CandidateSHA256); err != nil {
		return out, err
	}
	if err = checkSchedule(*r); err != nil {
		return out, err
	}
	if err = p.check("run.json", requestDigest(r.Cases, r.Expected), runStreams(*r)); err != nil {
		return out, err
	}
	if mode == "measure" && !maps.Equal(f.workloadPins(), r.Pins) {
		return out, errors.New("workload pins changed")
	}
	err = out.evaluate(p.Dir)
	return out, err
}

func (e evidence) replayAcceptance(r record.Run, candidate record.Tool) error {
	var a acceptanceReport
	if err := corpus.Read(filepath.Join(e.Accept.Dir, "acceptance.json"), &a); err != nil {
		return err
	}
	// The same bytes can be extracted to different locations.
	candidate.Path = a.Candidate.Path
	if candidate.Path == "" || a.Suite != "full" || a.Filter != "" || a.Version != record.Schema || a.Revision != e.Revision || a.Candidate != candidate || a.Inputs != requestDigest(r.Cases, r.Expected) {
		return errors.New("acceptance metadata changed")
	}
	s := session{run: r}
	scenarios, err := s.scenarios(candidate)
	if err != nil {
		return err
	}
	if len(a.Trials) != 90 || len(a.Trials) != 2*len(scenarios) {
		return errors.New("incomplete acceptance")
	}
	if err = e.Accept.check("acceptance.json", a.Inputs, acceptanceStreams(a.Trials)); err != nil {
		return err
	}
	for i, t := range a.Trials {
		sc := scenarios[i%len(scenarios)]
		cmd := record.Invocation{Path: candidate.Path, Args: sc.args, Interrupt: sc.interrupt}
		if t.Case != sc.model.ID || t.Round != 1+i/len(scenarios) || !reflect.DeepEqual(t.Command, cmd) || t.Failure != "" {
			return errors.New("failed or substituted acceptance trial")
		}
		raw, err := readCapture(e.Accept.Dir, trialName(t.Round, t.Case, "gotla"), t.Capture)
		if err != nil {
			return err
		}
		if err = validateScenario(sc, raw); err != nil {
			return err
		}
	}
	return nil
}

// Only fixed labels and numeric fields may leave the private reports.
func publicMetrics(d []compare.Decision) (string, error) {
	labels := map[string]string{"EWD840-EWD840": "EWD840", "MCPaxos-MCPaxosTiny": "MCPaxosTiny", "private-1": "Private 1", "private-2": "Private 2"}
	var b strings.Builder
	for _, v := range d {
		name, ok := labels[v.CaseID]
		if !ok || v.Gap != "" {
			return "", errors.New("unknown or incomplete comparison")
		}
		delete(labels, v.CaseID)
		fmt.Fprintf(&b, "%s %d %d %t %d %d %t\n", name, v.Candidate.WallNS, v.Manyan.WallNS, v.WallOK, v.Candidate.PeakBytes, v.Manyan.PeakBytes, v.MemoryOK)
	}
	if len(labels) != 0 {
		return "", errors.New("missing workload")
	}
	return b.String(), nil
}

func TestQualification(t *testing.T) {
	path, want := os.Getenv("GOTLA_EVIDENCE"), os.Getenv("GOTLA_EVIDENCE_SHA256")
	if path == "" && want == "" {
		t.Skip("requires external evidence and its independently retained SHA-256")
	}
	t.Chdir("../..")
	if !filepath.IsAbs(path) || external(path) != nil || !matches(path, want) {
		t.Fatal("untrusted evidence index")
	}
	var e evidence
	if err := corpus.Read(path, &e); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{e.Snapshot, e.Archive, e.Verify.Dir, e.Accept.Dir, e.Measure.Dir} {
		if !filepath.IsAbs(p) || external(p) != nil {
			t.Fatal("use external, absolute paths")
		}
	}
	data, err := e.checkArchive()
	if err != nil {
		t.Fatal(err)
	}
	f, err := e.freeze()
	if err != nil {
		t.Fatal(err)
	}
	verify, err := e.replayRun(e.Verify, "verify", f)
	if err != nil || len(verify.Gaps) > 0 || verify.Valid != 228 {
		t.Fatal("reference correctness incomplete", err)
	}
	measure, err := e.replayRun(e.Measure, "measure", f)
	if err != nil {
		t.Fatal(err)
	}
	v, m := verify.Run, measure.Run
	if err = e.checkBuildInfo(data, m.Go); err != nil {
		t.Fatal(err)
	}
	if v.Host != m.Host || v.Go != m.Go || !slices.Equal(v.Environment, m.Environment) {
		t.Fatal("reference platform changed")
	}
	if err = e.replayAcceptance(v, m.Tools["gotla"]); err != nil {
		t.Fatal(err)
	}
	decisions, verdict := compare.Decide(m, f.workloadPins())
	summary, err := publicMetrics(decisions)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("candidate and Manyan wall ns, wall pass, candidate and Manyan peak bytes, RSS pass\n" + summary)
	if verdict != nil {
		t.Fatal("TLA-006 failed")
	}
	if len(measure.Gaps) > 0 {
		if strings.TrimSpace(e.SecondaryGapReason) == "" {
			t.Fatal("secondary gaps require a recorded explanation")
		}
		t.Log("secondary timing gaps recorded")
	}
}
