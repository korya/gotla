package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
	"github.com/korya/gotla/internal/conformance/translation"
	"github.com/korya/gotla/internal/parser"
	"github.com/korya/gotla/internal/pluscal"
	"github.com/korya/gotla/internal/source"
	"github.com/korya/gotla/internal/syntax"
)

// Check the native front end only after the independent Java observations
// pass. The raw tree still has original labels, including duplicate names.
type algorithmFacts struct {
	Name                      string
	Labels, Actions, Fairness []string
	Diagnostic                string
	BodySHA256, AlgorithmCRC  string
	Declarations              []string
	body                      string
}

var (
	javaLabel    = regexp.MustCompile("\\[label +\\|-> \"(\\w+)\"")
	javaFairness = regexp.MustCompile("fairness +\\|-> \"(\\w+)\"")
	javaRename   = regexp.MustCompile("(?m)^\\\\\\* Label (\\w+) of (?:process|procedure) (\\w+) at line [0-9]+ col [0-9]+ changed to (\\w+)")
)

func compareAlgorithm(ctx context.Context, work string, row *translationTrial, text string) (*algorithmFacts, error) {
	f, e := source.New(row.Path, text)
	if e != nil {
		return nil, e
	}
	a, e := pluscal.Parse(ctx, f)
	var bound *pluscal.Bound
	if e == nil {
		bound, e = pluscal.Bind(ctx, a)
	}
	if row.Rejection != "" {
		if e == nil || e.At.File == nil || e.Kind != "syntax-error" && e.Kind != "semantic-error" {
			return nil, fmt.Errorf("expected located PlusCal error, got %v", e)
		}
		// Java points at goto and Go at its target. Require agreement
		// on the line and reason, and test exact Go spans separately.
		reason := ""
		diagnostic := strings.ToLower(strings.ReplaceAll(row.Rejection, "\"", ""))
		for _, prefix := range []string{"expected }", "missing label", "goto to non-existent label", "illegal character"} {
			if strings.Contains(diagnostic, prefix) {
				reason = prefix
				break
			}
		}
		if reason == "" || !strings.HasPrefix(e.Message, reason) {
			return nil, fmt.Errorf("unexpected rejection reason: %w", e)
		}
		line, _ := e.At.Position()
		if !strings.Contains(row.Rejection, fmt.Sprintf("line %d,", line)) {
			return nil, fmt.Errorf("unexpected rejection location: %w", e)
		}
		return &algorithmFacts{Diagnostic: e.Error()}, nil
	}
	if e != nil {
		return nil, e
	}
	tree, err := readTranslationFile(filepath.Join(work, "tree", "AST.tla"))
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(filepath.Base(row.Path), ".input.tla")
	if !strings.HasSuffix(name, ".tla") {
		name += ".tla"
	}
	generated, err := readTranslationFile(filepath.Join(work, "fresh", name))
	if err != nil {
		return nil, err
	}
	facts := &algorithmFacts{Name: a.Name.Text()}
	if !strings.Contains(tree, "name  |-> \""+facts.Name+"\"") {
		return facts, fmt.Errorf("algorithm name %s differs", facts.Name)
	}
	renames := map[string]string{}
	for _, m := range javaRename.FindAllStringSubmatch(generated, -1) {
		renames[m[2]+"."+m[1]] = m[3]
	}
	var actions, labels, fairness []string
	for _, m := range javaLabel.FindAllStringSubmatch(tree, -1) {
		labels = append(labels, m[1])
	}
	for _, m := range javaFairness.FindAllStringSubmatch(tree, -1) {
		fairness = append(fairness, m[1])
	}
	var visit func(string, []*pluscal.Step)
	visit = func(owner string, steps []*pluscal.Step) {
		for _, s := range steps {
			if s.Label != "" {
				original := s.Label
				if s.LabelAt.File != nil {
					original = s.LabelAt.Text()
				}
				action := original
				if renamed, ok := renames[owner+"."+original]; ok {
					action = renamed
					delete(renames, owner+"."+original)
				}
				facts.Labels = append(facts.Labels, original)
				facts.Actions = append(facts.Actions, s.Label)
				actions = append(actions, action)
			}
			for _, branch := range s.Branches {
				visit(owner, branch)
			}
		}
	}
	for _, rs := range [][]pluscal.Routine{a.Procedures, a.Processes} {
		for i := range rs {
			r := &rs[i]
			if r.Domain != nil {
				facts.Fairness = append(facts.Fairness, map[pluscal.Fairness]string{pluscal.Default: "unfair", pluscal.Weak: "wf", pluscal.Strong: "sf"}[r.Fair])
			}
			visit(r.Name.Text(), bound.Bodies[r])
		}
	}
	visit("", bound.Main)
	if !slices.Equal(labels, facts.Labels) {
		return facts, fmt.Errorf("labels: Java %v, Go %v", labels, facts.Labels)
	}
	if len(renames) > 0 || !slices.Equal(actions, facts.Actions) {
		return facts, fmt.Errorf("renamed labels: Java %v, Go %v", actions, facts.Actions)
	}
	if !slices.Equal(fairness, facts.Fairness) {
		return facts, fmt.Errorf("process fairness: Java %v, Go %v", fairness, facts.Fairness)
	}
	facts.AlgorithmCRC, e = pluscal.AlgorithmChecksum(ctx, bound)
	if e != nil {
		return facts, e
	}
	compiled, e := pluscal.Compile(ctx, bound)
	if e != nil {
		return facts, e
	}
	block, err := translation.Extract(generated)
	if err != nil {
		return facts, err
	}
	if block.Algorithm != facts.AlgorithmCRC {
		return facts, fmt.Errorf("algorithm checksum: Java %s, Go %s", block.Algorithm, facts.AlgorithmCRC)
	}
	expected, err := translationAPI(ctx, block.Body)
	if err != nil {
		return facts, fmt.Errorf("Java declarations: %w", err)
	}
	facts.body = compiled.Body
	facts.BodySHA256 = record.Digest([]byte(compiled.Body))
	facts.Declarations, err = translationAPI(ctx, compiled.Body)
	if err != nil {
		return facts, fmt.Errorf("Go declarations: %w", err)
	}
	if !slices.Equal(expected, facts.Declarations) {
		return facts, fmt.Errorf("declarations: Java %v, Go %v", expected, facts.Declarations)
	}
	saved, e := source.New(name, generated)
	if e != nil {
		return facts, e
	}
	evidence, e := pluscal.Inspect(ctx, saved)
	if e != nil {
		return facts, e
	}
	if len(evidence) != 1 || evidence[0].Body != "match" || evidence[0].Algorithm != "match" {
		return facts, fmt.Errorf("unexpected metadata for fresh Java translation: %+v", evidence)
	}
	return facts, nil
}

// Compare the names and arities visible to the original module and cfg.
// Keep tuple order because it affects existing references to vars.
func translationAPI(ctx context.Context, body string) ([]string, error) {
	f, e := source.New("Generated.tla", "---- MODULE Generated ----\n"+body+"\n====")
	if e != nil {
		return nil, e
	}
	t, e := parser.Parse(ctx, f)
	if e != nil {
		return nil, e
	}
	var names []string
	for i := t.First(t.Root); i != 0; i = t.Next(i) {
		name := t.Name(i)
		switch t.Nodes[i].Kind {
		case syntax.Variable:
			name = "VARIABLE " + name
		case syntax.Constant:
			name = "CONSTANT " + name
		case syntax.Function, syntax.Definition:
			n := 0
			for j := t.First(i); j != 0 && t.Next(j) != 0; j = t.Next(j) {
				n++
			}
			if name == "vars" {
				node := t.Nodes[t.Last(i)]
				for j := node.First; j < node.End; j++ {
					name += t.Text(j)
				}
			}
			name = fmt.Sprintf("%s/%d", name, n)
		default:
			return nil, fmt.Errorf("unexpected generated declaration %s", name)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

func (p translationProbe) native(ctx context.Context, work string, row *translationTrial, text string, example bool) error {
	facts, err := compareAlgorithm(ctx, work, row, text)
	row.Native = facts
	if err != nil || row.Rejection != "" {
		return err
	}
	body := facts.body
	facts.body = ""
	if err := os.WriteFile(filepath.Join(work, "native-body.tla"), []byte(body), 0600); err != nil {
		return err
	}
	// Public examples can require additional proof libraries. The optional
	// full-module experiment supplies those dependencies in isolated copies.
	if example {
		return nil
	}
	name := strings.TrimSuffix(filepath.Base(row.Path), ".input.tla") + ".tla"
	fresh, err := readTranslationFile(filepath.Join(work, "fresh", name))
	if err != nil {
		return err
	}
	block, err := translation.Extract(fresh)
	if err != nil {
		return err
	}
	return p.validate(ctx, filepath.Join(work, "native"), name, block.Before+body+block.After, "")
}
