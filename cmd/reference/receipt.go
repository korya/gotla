package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/korya/gotla/internal/conformance/record"
)

func requestDigest(cases []record.Case, expected map[string]record.Expectation) string {
	// Include the ordered requests, unlike Case.Identity used for deduplication.
	b, err := json.Marshal(struct {
		Cases    []record.Case
		Expected map[string]record.Expectation
	}{cases, expected})
	if err != nil {
		panic(err)
	} // these types contain only JSON primitives
	return record.Digest(b)
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func runStreams(r record.Run) []string {
	var names []string
	for _, t := range r.Trials {
		names = append(names, trialName(t.Round, t.CaseID, t.Tool))
	}
	return names
}

func acceptanceStreams(trials []acceptanceTrial) []string {
	var names []string
	for _, t := range trials {
		names = append(names, trialName(t.Round, t.Case, "gotla"))
	}
	return names
}

func makeReceipt(dir, source, inputs, id string, names []string) (record.Receipt, error) {
	r := record.Receipt{Version: 1, ID: id, Inputs: inputs, Source: source}
	for _, name := range names {
		if filepath.Base(name) != name {
			return r, fmt.Errorf("invalid trial directory")
		}
		pair := record.Streams{Trial: name}
		for _, stream := range []string{"stdout", "stderr"} {
			hash, err := fileDigest(filepath.Join(dir, name, stream))
			if err != nil && !os.IsNotExist(err) {
				return r, err
			}
			// Failed launches can have no output. The missing stream is explicit.
			if stream == "stdout" {
				pair.Stdout = hash
			} else {
				pair.Stderr = hash
			}
		}
		r.Streams = append(r.Streams, pair)
	}
	return r, nil
}

func seal(dir, file, inputs string, names []string) error {
	source, err := fileDigest(filepath.Join(dir, file))
	if err != nil {
		return err
	}
	r, err := makeReceipt(dir, source, inputs, filepath.Base(dir), names)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "receipt.json")
	if err = write(path, r); err != nil {
		return err
	}
	hash, err := fileDigest(path)
	if err == nil {
		fmt.Fprintln(os.Stderr, "Receipt SHA256", hash)
	}
	return err
}

func sealRun(dir string, r record.Run) error {
	return seal(dir, "run.json", requestDigest(r.Cases, r.Expected), runStreams(r))
}
