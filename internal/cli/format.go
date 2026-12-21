package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/korya/gotla/internal/authoring"
	"github.com/korya/gotla/internal/source"
)

const fmtUsage = "gotla fmt MODULE.tla [--check | --write]"

const translateUsage = "gotla translate MODULE.tla [--check | --write [--replace]]"

func (c CLI) author(ctx context.Context, command string, args []string, out, stderr io.Writer) int {
	var r authoring.Request
	translate := command == "translate"
	usage, needs := fmtUsage, "needs formatting"
	if translate {
		usage, needs = translateUsage, "needs translation"
	}
	replace := false
	for _, arg := range args {
		switch {
		case arg == "--replace" && translate && !replace:
			replace = true
		case arg == "--check" && r.Mode == authoring.Preview:
			r.Mode = authoring.Check
		case arg == "--write" && r.Mode == authoring.Preview:
			r.Mode = authoring.Write
		case arg != "" && !strings.HasPrefix(arg, "-") && r.Path == "":
			r.Path = arg
		default:
			fmt.Fprintln(stderr, "usage:", usage)
			return 3
		}
	}
	if r.Path == "" || replace && r.Mode != authoring.Write {
		fmt.Fprintln(stderr, "usage:", usage)
		return 3
	}
	var result authoring.Result
	var e *source.Error
	if translate {
		result, e = c.Translate(ctx, authoring.TranslationRequest{Request: r, Replace: replace})
	} else {
		result, e = c.Format(ctx, r)
	}
	if e != nil {
		if e.At.File != nil {
			fmt.Fprintln(stderr, e)
		} else {
			fmt.Fprintln(stderr, r.Path+":", e)
		}
		switch e.Kind {
		case "unsupported", "cancelled":
			return 2
		case "semantic-error", "syntax-error", "missing", "arguments":
			return 3
		default:
			return 4
		}
	}
	if r.Mode == authoring.Check && result.Changed {
		fmt.Fprintln(stderr, r.Path+": "+needs)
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
