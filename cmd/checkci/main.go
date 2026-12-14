// Command checkci runs isolated package tests and benchmark smoke checks.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/korya/gotla/internal/testcheck"
)

func check() error {
	var workloads testcheck.Registry
	data, err := os.ReadFile("internal/testcheck/workloads.json")
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &workloads); err != nil {
		return err
	}
	rules, err := os.Open("internal/archtest/packages.json")
	if err != nil {
		return err
	}
	defer rules.Close()
	if err = workloads.Validate(rules); err != nil {
		return err
	}
	for _, bench := range []bool{false, true} {
		args := []string{"test", "-count=1", "-json"}
		if bench {
			args = append(args, "-run", "^$", "-bench", ".", "-benchmem", "-benchtime=1x")
		}
		cmd := exec.Command("go", append(args, "./...")...)
		cmd.Stderr = os.Stderr
		events, runErr := cmd.Output()
		if err = workloads.Check(bytes.NewReader(events), bench, os.Stdout); err != nil {
			return err
		}
		if runErr != nil {
			return runErr
		}
	}
	return nil
}

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
