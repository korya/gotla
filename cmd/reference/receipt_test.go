package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/korya/gotla/internal/conformance/compare"
	"github.com/korya/gotla/internal/conformance/record"
)

func TestReceipt(t *testing.T) {
	s, pins, fake := measurement(t)
	if err := s.collect(t.Context(), pins, fake); err != nil {
		t.Fatal(err)
	}
	dirs, err := filepath.Glob(filepath.Join(s.base, "runs", "measure-*"))
	if err != nil || len(dirs) != 1 {
		t.Fatal(err)
	}
	dir := dirs[0]
	digest, err := fileDigest(filepath.Join(dir, "receipt.json"))
	if err != nil {
		t.Fatal(err)
	}
	p := runPin{Dir: dir, SHA256: digest}
	r := s.run
	f := frozen{cases: r.Cases, expected: r.Expected, tools: pins}
	e := evidence{Revision: r.Revision, CandidateSHA256: s.candidate.SHA256}
	valid, err := e.replayRun(p, "measure", f)
	if err != nil || valid.Valid != 80 || valid.Performance != "pass" {
		t.Fatal(err, valid.Valid)
	}
	for _, name := range []string{"java", "tlc", "manyan", "everystate", "gotla"} {
		t.Run(name, func(t *testing.T) {
			original := r.Tools[name]
			defer func() { r.Tools[name] = original }()
			changed := original
			changed.SHA256 = record.Digest([]byte("different"))
			r.Tools[name] = changed
			if f.checkTools(r, e.CandidateSHA256) == nil {
				t.Fatal("accepted substituted pin")
			}
			tool := name
			if name == "java" {
				tool = "tlc"
			}
			if name != "gotla" && verifyTool(r.Tools, tool) == nil {
				t.Fatal("accepted substituted file")
			}
		})
	}
	changed := r
	changed.Cases = slices.Clone(r.Cases)
	changed.Cases[0].Checks = []string{"Other"}
	if f.checkRequests(changed) == nil {
		t.Fatal("accepted changed checks")
	}
	changed = r
	changed.Trials = slices.Clone(r.Trials)
	changed.Trials[0], changed.Trials[1] = changed.Trials[1], changed.Trials[0]
	if checkSchedule(changed) == nil {
		t.Fatal("swapped trials")
	}
	changed.Trials = changed.Trials[1:]
	if checkSchedule(changed) == nil {
		t.Fatal("missing trial")
	}
	inputs := requestDigest(r.Cases, r.Expected)
	streams := runStreams(r)
	if p.check("run.json", "other", streams) == nil {
		t.Fatal("accepted unreviewed inputs")
	}
	if (runPin{Dir: dir, SHA256: "bad"}).check("run.json", inputs, streams) == nil {
		t.Fatal("untrusted receipt")
	}
	other := filepath.Join(s.base, "other")
	if err = os.Symlink(dir, other); err != nil {
		t.Fatal(err)
	}
	if (runPin{Dir: other, SHA256: digest}).check("run.json", inputs, streams) == nil {
		t.Fatal("cross-run receipt")
	}
	for _, name := range []string{"stdout", "stderr"} {
		path := filepath.Join(dir, streams[0], name)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		if p.check("run.json", inputs, streams) == nil {
			t.Fatal("changed stream")
		}
		if err = os.WriteFile(path, before, 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Losing a secondary tool keeps a visible report gap. The measured
	// pair can still meet both numerical bounds.
	r.Trials[0].Capture.Failure = "timeout"
	failed := report{Run: r}
	if err = failed.evaluate(dir); err != nil || len(failed.Gaps) == 0 || failed.Performance != "pass" {
		t.Fatal("secondary timing failure", err)
	}
	if err = write(filepath.Join(dir, "run.json"), r); err != nil {
		t.Fatal(err)
	}
	if p.check("run.json", inputs, streams) == nil {
		t.Fatal("modified run")
	}
}

func TestPublicMetrics(t *testing.T) {
	d := []compare.Decision{{CaseID: "private-1"}, {CaseID: "private-2"}, {CaseID: "EWD840-EWD840"}, {CaseID: "MCPaxos-MCPaxosTiny"}}
	if out, err := publicMetrics(d); err != nil || !strings.Contains(out, "Private 1") || strings.Contains(out, "private-") {
		t.Fatal("invalid fixed labels")
	}
	const secret = "sentinel-should-never-be-shared"
	for _, bad := range []compare.Decision{{CaseID: secret}, {CaseID: "private-1", Gap: secret}, {CaseID: "private-2"}} {
		d[0] = bad
		if out, err := publicMetrics(d); err == nil || out != "" || strings.Contains(err.Error(), secret) {
			t.Fatal("unsafe public output")
		}
	}
}

func TestArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "candidate.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	header := zip.FileHeader{Name: "gotla"}
	header.SetMode(0755)
	out, err := w.CreateHeader(&header)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("candidate")
	if _, err = out.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	hash, err := fileDigest(path)
	if err != nil {
		t.Fatal(err)
	}
	e := evidence{Archive: path, ArchiveSHA256: hash, CandidateSHA256: record.Digest(data)}
	if _, err = e.checkArchive(); err != nil {
		t.Fatal(err)
	}
	e.CandidateSHA256 = hash
	if _, err = e.checkArchive(); err == nil {
		t.Fatal("wrong candidate")
	}
	e.CandidateSHA256 = record.Digest(data)
	if err = os.Truncate(path, 16); err != nil {
		t.Fatal(err)
	}
	if _, err = e.checkArchive(); err == nil {
		t.Fatal("damaged ZIP")
	}
}
