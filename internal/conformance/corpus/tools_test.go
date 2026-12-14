package corpus

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/korya/gotla/internal/conformance/record"
)

func TestInstall(t *testing.T) {
	// Exercise downloads and extraction offline, including corrupt bytes on
	// either side of the cache boundary.
	bin, cache := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	for name, script := range map[string]string{
		"curl": `while [ "$1" != "-o" ]; do shift; done
printf '%s' "$3" > "$2"`,
		"tar": `printf '%s' extracted > "$4/tool"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	digest := func(s string) string { return record.Digest([]byte(s)) }
	pins := []record.Tool{
		{Name: "one", Path: "tool", SHA256: digest("binary"), URL: "binary"},
		{Name: "two", Path: "tool", SHA256: digest("extracted"), URL: "archive", Archive: digest("archive")},
	}
	files := map[string]record.File{"Model.tla": {URL: "source", SHA256: digest("source")}}
	if Tools(cache, pins)["one"].Path != "" {
		t.Fatal("missing executable accepted")
	}
	if err := Install(cache, files, pins); err != nil {
		t.Fatal(err)
	}
	tools := Tools(cache, pins)
	for _, name := range []string{"one", "two"} {
		if tools[name].Path == "" {
			t.Fatal(name)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if err := Install(cache, files, pins); err != nil {
		t.Fatal("cache miss", err)
	}
	if err := os.WriteFile(tools["one"].Path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if Tools(cache, pins)["one"].Path != "" || Install(cache, files, pins) == nil {
		t.Fatal("corrupt cache accepted")
	}
	t.Setenv("PATH", bin)
	pins[0].URL = "corrupt"
	if Install(cache, files, pins) == nil || Tools(cache, pins)["one"].Path != "" {
		t.Fatal("corrupt download accepted")
	}
	pins[1].SHA256 = digest("unexpected")
	if Install(cache, files, pins[1:]) == nil {
		t.Fatal("bad extraction accepted")
	}
}
