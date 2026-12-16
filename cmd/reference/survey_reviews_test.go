package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/frontend"
	"github.com/korya/gotla/internal/conformance/record"
)

type surveyReview struct {
	Case  record.Case
	Facts record.FrontFacts
}
type reviews map[string]surveyReview

func surveyReviews(t *testing.T) reviews {
	t.Helper()
	var die surveyReview
	surveyRequire(t, corpus.Read("testdata/compatibility/diehard.json", &die))
	var pub corpus.Manifest
	var facts map[string]record.FrontFacts
	surveyRequire(t, corpus.Read("testdata/suites/public.json", &pub))
	surveyRequire(t, corpus.Read("testdata/frontend/public.json", &facts))
	surveyRequire(t, corpus.Read("testdata/expected/public.json", &pub.Expected))
	cases, err := pub.Resolve()
	surveyRequire(t, err)
	r := reviews{}
	add := func(project string, v surveyReview) {
		base := "specifications/" + project + "/"
		if v.Case.Identity() != v.Facts.Identity {
			t.Fatalf("stale review %s", v.Case.ID)
		}
		r[base+v.Case.Root+".tla|"+base+v.Case.Config] = v
	}
	add("DieHard", die)
	for _, c := range cases {
		switch c.ID {
		case "EWD840-EWD840":
			add("ewd840", surveyReview{c, facts[c.ID]})
		case "MCPaxos-MCPaxosTiny":
			add("PaxosHowToWinATuringAward", surveyReview{c, facts[c.ID]})
		}
	}
	if len(r) != 3 {
		t.Fatal("missing compatibility review")
	}
	return r
}
func (r reviews) digest() string {
	data, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return record.Digest(data)
}
func (r reviews) inspect(dir string, p compat.Pair) string {
	v, ok := r[p.Key()]
	if !ok {
		return ""
	}
	for name, f := range v.Case.Files {
		if !matches(filepath.Join(dir, name), f.SHA256) {
			return "different reviewed inputs"
		}
	}
	if err := frontend.Check(context.Background(), dir, v.Case, v.Facts); err != nil {
		return err.Error()
	}
	return "verified"
}

// Keep harness-only edits possible while the product and binding inspector
// must match the clean revision embedded in the supplied binary.
func surveyBuild(tool record.Tool) (string, error) {
	rev, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		return "", err
	}
	revision := strings.TrimSpace(string(rev))
	status, err := exec.Command("git", "status", "--porcelain", "--untracked-files=all", "--", "go.mod", "go.sum", "cmd/gotla", "internal", ":(exclude)internal/conformance/compatibility", ":(exclude)internal/archtest", ":(exclude)internal/testcheck").Output()
	if err != nil {
		return "", err
	}
	if len(status) != 0 {
		return "", fmt.Errorf("dirty checker or inspector: %s", status)
	}
	data, err := os.ReadFile(tool.Path)
	if err != nil {
		return "", err
	}
	return revision, (evidence{Revision: revision}).checkBuildInfo(data, runtime.Version())
}
