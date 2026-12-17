package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	compat "github.com/korya/gotla/internal/conformance/compatibility"
	"github.com/korya/gotla/internal/conformance/corpus"
	"github.com/korya/gotla/internal/conformance/frontend"
	"github.com/korya/gotla/internal/conformance/record"
)

type reviewSpec struct {
	Project, Root, Config                         string
	Modules, Builtins, Checks, Completed, Pending []string
	Facts                                         frontend.SurveyFacts
	Temporal                                      *bool
	Kind, Property, Count, Rule, Location         string
	Actions, Labels                               []string
	Events                                        []int
	EventPhase, Warning                           string
}
type reviewFile struct {
	Revision, Catalog string
	Reviews           []reviewSpec
}
type surveyReview struct {
	Spec  reviewSpec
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
			add("ewd840", surveyReview{Case: c, Facts: facts[c.ID]})
		case "MCPaxos-MCPaxosTiny":
			add("PaxosHowToWinATuringAward", surveyReview{Case: c, Facts: facts[c.ID]})
		}
	}
	data, err := readLog("testdata/compatibility/reviews.json")
	surveyRequire(t, err)
	var file reviewFile
	surveyRequire(t, compat.StrictJSON(data, &file))
	cat, _, err := surveyInputs()
	surveyRequire(t, err)
	if file.Revision != cat.Revision || !matches("testdata/compatibility/catalog.json", file.Catalog) {
		t.Fatal("stale review catalog")
	}
	out := reviews{}
	for _, spec := range file.Reviews {
		key, c, err := spec.resolve(cat)
		surveyRequire(t, err)
		if _, ok := out[key]; ok {
			t.Fatal("duplicate review", key)
		}
		v := r[key]
		if v.Case.ID != "" {
			if c.Identity() != v.Case.Identity() || !slices.Equal(v.Case.Checks, c.Checks) || !slices.Equal(v.Facts.Settings, spec.Facts.Settings) {
				t.Fatal("changed existing review", key)
			}
			delete(r, key)
		} else {
			v.Case = c
		}
		v.Spec = spec
		out[key] = v
	}
	if len(r) != 0 {
		t.Fatal("lost existing review")
	}
	return out
}

func (v reviewSpec) resolve(cat compat.Catalog) (string, record.Case, error) {
	c := record.Case{ID: v.Root, Root: v.Root, Config: v.Config, Checks: v.Checks, Files: map[string]record.File{}}
	dir := "specifications/" + v.Project + "/"
	key := dir + v.Root + ".tla|" + dir + v.Config
	invalid := fmt.Errorf("invalid review %s", key)
	if path.Clean(dir) != strings.TrimSuffix(dir, "/") || path.Base(v.Config) != v.Config || !strings.HasSuffix(v.Config, ".cfg") || !slices.Contains(v.Modules, v.Root) ||
		v.Temporal == nil || v.Builtins == nil || v.Facts.Standard == nil || v.Events == nil || v.Actions == nil || v.Labels == nil ||
		v.Completed == nil || v.Pending == nil ||
		len(v.Facts.Bindings) == 0 || v.Facts.Settings == nil || v.Checks == nil {
		return "", c, invalid
	}
	for _, name := range v.Modules {
		file := name + ".tla"
		sha := cat.Files[dir+file]
		if sha == "" && name != v.Root {
			sha = cat.Libraries[file]
		}
		if len(sha) != 64 || path.Base(file) != file || c.Files[file].SHA256 != "" || slices.Contains(v.Builtins, name) {
			return "", c, invalid
		}
		c.Files[file] = record.File{SHA256: sha}
	}
	sha := cat.Files[dir+v.Config]
	if len(sha) != 64 {
		return "", c, invalid
	}
	c.Files[v.Config] = record.File{SHA256: sha}
	names := slices.Concat(v.Completed, v.Pending)
	slices.Sort(names)
	checks := slices.Clone(v.Checks)
	slices.Sort(checks)
	if !slices.Equal(names, checks) || len(slices.Compact(names)) != len(checks) || slices.Contains(checks, "") {
		return "", c, invalid
	}
	if v.Warning != "" && v.Warning != "singleton" && v.Warning != "constraints" ||
		v.Warning == "singleton" && v.Facts.Symmetry == "" || v.Warning == "constraints" && !*v.Temporal {
		return "", c, invalid
	}
	if len(v.Events) == 0 && v.EventPhase != "" || len(v.Events) > 0 && v.EventPhase != "startup" && v.EventPhase != "initial" {
		return "", c, invalid
	}
	for _, arity := range v.Events {
		if arity != 1 && arity != 2 {
			return "", c, invalid
		}
	}
	if v.Kind == "pass" {
		count, err := strconv.Atoi(v.Count)
		if err != nil || count < 0 || (count == 0) != v.Facts.ConstantsOnly || (v.Facts.ConstantsOnly && (len(v.Checks) > 0 || v.Facts.View != "" || v.Facts.Symmetry != "" || *v.Temporal)) {
			return "", c, invalid
		}
		if v.Facts.View != "" && (*v.Temporal || v.Facts.Symmetry != "") {
			return "", c, invalid
		}
		if v.Rule != "" || v.Property != "" || v.Count == "" || len(v.Pending)+len(v.Actions)+len(v.Labels) != 0 || v.Location != "" {
			return "", c, invalid
		}
	} else {
		rules := map[string]string{
			"jugs-v1": "invariant NotSolved", "jug-map-v1": "invariant NotSolved",
			"refinement-v1": "action Refinement", "clock-v1": "temporal ErrorTemporal",
			"crossing-v1": "invariant Solution", "queens-v1": "invariant NoSolutions",
			"queens-pluscal-v1": "invariant NoSolutions", "klotski-v1": "invariant KlotskiGoal",
			"cascade-v1": "invariant Safety", "patient-v1": "invariant Safety",
			"commit-v1": "invariant AC1", "spanning-v1": "invariant TypeOK",
		}
		if v.Facts.ConstantsOnly || v.Facts.View != "" || v.Facts.Symmetry != "" {
			return "", c, invalid
		}
		if rules[v.Rule] != v.Kind+" "+v.Property || !slices.Contains(v.Completed, v.Property) ||
			v.Count != "" || v.Location == "" || len(v.Actions) < 2 || len(v.Labels) == 0 || *v.Temporal != (v.Kind == "temporal") {
			return "", c, invalid
		}
	}
	return key, c, nil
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
	if v.Facts.Identity != "" {
		if err := frontend.Check(context.Background(), dir, v.Case, v.Facts); err != nil {
			return err.Error()
		}
	}
	if err := frontend.CheckSurvey(context.Background(), dir, v.Case, v.Spec.Facts); err != nil {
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
