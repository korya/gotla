package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/korya/gotla/internal/authoring"
)

const fmtUsage = "gotla fmt MODULE.tla [--check | --write]"

func (c CLI) format(ctx context.Context, args []string, out, stderr io.Writer) int {
	var r authoring.Request
	for _, arg := range args {
		switch {
		case arg == "--check" && r.Mode == authoring.Preview:
			r.Mode = authoring.Check
		case arg == "--write" && r.Mode == authoring.Preview:
			r.Mode = authoring.Write
		case arg != "" && !strings.HasPrefix(arg, "-") && r.Path == "":
			r.Path = arg
		default:
			fmt.Fprintln(stderr, "usage:", fmtUsage)
			return 3
		}
	}
	if r.Path == "" {
		fmt.Fprintln(stderr, "usage:", fmtUsage)
		return 3
	}
	result, e := c.Format(ctx, r)
	if e != nil {
		if e.At.File != nil {
			fmt.Fprintln(stderr, e)
		} else {
			fmt.Fprintln(stderr, r.Path+":", e)
		}
		switch e.Kind {
		case "unsupported", "cancelled":
			return 2
		case "syntax-error", "missing", "arguments":
			return 3
		default:
			return 4
		}
	}
	if r.Mode == authoring.Check && result.Changed {
		fmt.Fprintln(stderr, r.Path+": needs formatting")
		return 1
	}
	if r.Mode == authoring.Preview {
		n, err := out.Write(result.Preview)
		if err == nil && n != len(result.Preview) {
			err = io.ErrShortWrite
		}
		if err != nil {
			fmt.Fprintln(stderr, "write preview:", err)
			return 4
		}
	}
	return 0
}
