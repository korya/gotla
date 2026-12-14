// Package sany decodes development-only observations from the pinned Java tools.
package sany

import (
	"encoding/xml"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

func Check(root string, raw record.Capture, expected string) error {
	log := raw.Stdout + "\n" + raw.Stderr
	if raw.Failure != "" {
		return fmt.Errorf("SANY: %s", raw.Failure)
	}
	if strings.HasPrefix(expected, "syntax-error:") {
		parts := strings.Split(expected, ":")
		if len(parts) != 4 || parts[1] != root+".tla" {
			return fmt.Errorf("invalid syntax expectation")
		}
		line, e1 := strconv.Atoi(parts[2])
		column, e2 := strconv.Atoi(parts[3])
		location := fmt.Sprintf("line %d, column %d ", line, column)
		if e1 == nil && e2 == nil && raw.Exit != 0 && strings.Contains(log, "***Parse Error***") && strings.Contains(log, "In module "+root+"\n") && strings.Contains(log, location) {
			return nil
		}
		return fmt.Errorf("unconfirmed syntax diagnostic")
	}
	if raw.Exit != 0 || strings.Contains(log, "*** Errors:") || strings.Contains(log, "Semantic errors:") || strings.Contains(log, "***Parse Error***") || strings.Contains(log, "*** Abort") || !strings.Contains(log, "Semantic processing of module "+root+"\n") {
		return fmt.Errorf("SANY rejected or omitted %s", root)
	}
	return nil
}

type entry struct {
	UID      string   `xml:"UID"`
	Decl     string   `xml:"OpDeclNode>uniquename"`
	Operator operator `xml:"UserDefinedOpKind"`
}

type substitution struct {
	Name       string `xml:"OpDeclNodeRef>UID"`
	Decl       string `xml:"OpApplNode>operator>OpDeclNodeRef>UID"`
	Definition string `xml:"OpApplNode>operator>UserDefinedOpKindRef>UID"`
}

func substitutions(entries []entry, f record.FrontFacts) error {
	names := map[string]string{}
	var selected []substitution
	for _, entry := range entries {
		name := entry.Decl
		if name == "" {
			name = entry.Operator.Name
		}
		names[entry.UID] = name
		if entry.Operator.Name == f.Instance {
			selected = entry.Operator.Body.Bindings
		}
	}
	got := map[string]string{}
	for _, binding := range selected {
		id := binding.Decl
		if id == "" {
			id = binding.Definition
		}
		got[names[binding.Name]] = names[id]
	}
	if len(selected) != len(f.Substitutions) || !maps.Equal(got, f.Substitutions) {
		return fmt.Errorf("SANY substitution mismatch for %s", f.Instance)
	}
	return nil
}

type operator struct {
	Name   string `xml:"uniquename"`
	Level  *int   `xml:"level"`
	Arity  *int   `xml:"arity"`
	File   string `xml:"location>filename"`
	Line   int    `xml:"location>line>begin"`
	Column int    `xml:"location>column>begin"`
	Body   struct {
		Expr     expression     `xml:"OpApplNode"`
		Bindings []substitution `xml:"SubstInNode>substs>Subst"`
	} `xml:"body"`
}

type expression struct {
	Children []expression `xml:"operands>OpApplNode"`
}

func (x expression) counts(out *[]int) {
	if len(x.Children) == 0 {
		return
	}
	*out = append(*out, len(x.Children))
	for _, c := range x.Children {
		c.counts(out)
	}
}

func Export(root string, raw record.Capture, f record.FrontFacts) error {
	if raw.Exit != 0 || raw.Failure != "" || strings.Contains(raw.Stderr, "Semantic errors:") {
		return fmt.Errorf("SANY XML export failed")
	}
	var doc struct {
		XMLName xml.Name `xml:"modules"`
		Root    string   `xml:"RootModule"`
		Entries []entry  `xml:"context>entry"`
	}
	dec := xml.NewDecoder(strings.NewReader(raw.Stdout))
	if err := dec.Decode(&doc); err != nil {
		return err
	}
	if strings.TrimSpace(raw.Stdout[dec.InputOffset():]) != "" {
		return fmt.Errorf("unexpected text after XML")
	}
	if doc.Root != root {
		return fmt.Errorf("unexpected XML root %s", doc.Root)
	}
	if f.Instance != "" {
		if err := substitutions(doc.Entries, f); err != nil {
			return err
		}
	}
	for _, entry := range doc.Entries {
		a := entry.Operator
		if a.File != root || a.Name != f.Symbol.Name || a.Line != f.Symbol.Line {
			continue
		}
		if a.Arity == nil || a.Level == nil || *a.Arity != f.Symbol.Arity || *a.Level != f.Symbol.Level || a.Column != f.Symbol.Column {
			return fmt.Errorf("SANY declaration mismatch")
		}
		if len(f.ListSizes) > 0 {
			var sizes []int
			a.Body.Expr.counts(&sizes)
			if !slices.Equal(sizes, f.ListSizes) {
				return fmt.Errorf("SANY grouping mismatch %v", sizes)
			}
		}
		return nil
	}
	return fmt.Errorf("missing SANY declaration %s", f.Symbol.Name)
}
