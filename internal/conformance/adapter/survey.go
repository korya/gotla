package adapter

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/korya/gotla/internal/conformance/record"
)

var totals = regexp.MustCompile(`^[0-9,]+ states generated, [0-9,]+ distinct states found, [0-9,]+ states? left on queue\.$`)

// SurveyTrace reads the pinned TLC text protocol. Keep action evidence apart
// from values so that the same replay rule can check either tool's path.
func SurveyTrace(text string) (record.Witness, []string, error) {
	var w record.Witness
	var labels []string
	var state record.State
	var name string
	var value strings.Builder
	flush := func() {
		if name != "" {
			state[name] = value.String()
			value.Reset()
			name = ""
		}
	}
	started, ended := false, false
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if line == "Error: The behavior up to this point is:" || line == "Error: The following behavior constitutes a counter-example:" {
			if started {
				return w, nil, errors.New("duplicate trace")
			}
			started = true
			continue
		}
		if !started || line == "" {
			continue
		}
		if ended {
			if strings.HasPrefix(line, "State ") || strings.HasPrefix(line, "Back to state ") || assignment.MatchString(line) {
				return w, nil, errors.New("trace after summary")
			}
			continue
		}
		if name != "" && strings.HasPrefix(line, " ") {
			value.WriteByte('\n')
			value.WriteString(line)
			continue
		}
		flush()
		n := len(w.States)
		if m := assignment.FindStringSubmatch(line); m != nil && n > 0 && w.Loop == 0 {
			if _, ok := state[m[1]]; ok {
				return w, nil, fmt.Errorf("state %d: duplicate variable", n)
			}
			name = m[1]
			value.WriteString(m[2])
			continue
		}
		if n > 0 && len(state) == 0 {
			return w, nil, fmt.Errorf("state %d: empty", n)
		}
		if totals.MatchString(line) {
			ended = true
			continue
		}
		if strings.HasPrefix(line, "Finished checking temporal properties in ") && w.Loop != 0 {
			continue
		}
		if w.Loop != 0 {
			return w, nil, errors.New("nonterminal loop")
		}
		if m := back.FindStringSubmatch(line); m != nil {
			target, err := strconv.Atoi(m[1])
			if err != nil || target < 1 || target > n {
				return w, nil, errors.New("bad back edge")
			}
			w.Loop = target
			continue
		}
		m := header.FindStringSubmatch(line)
		if m == nil || m[1] != strconv.Itoa(n+1) || n >= 1<<16 {
			return w, nil, fmt.Errorf("expected state %d", n+1)
		}
		if n > 0 && m[2] == "Stuttering" {
			w.Loop = n
			continue
		}
		if (n == 0) != (m[2] == "<Initial predicate>") {
			return w, nil, fmt.Errorf("state %d: initial label", n+1)
		}
		state = record.State{}
		w.States = append(w.States, state)
		labels = append(labels, m[2])
	}
	if !ended || len(labels) == 0 {
		return w, nil, errors.New("missing or truncated trace")
	}
	return w, labels, nil
}

// SurveyEvents recognizes output only during the reviewed phases. Group
// wrapped expressions before handing each Print/PrintT event to the value reader.
func SurveyEvents(text, expectedPhase, warning string) ([]string, error) {
	var events []string
	var event strings.Builder
	var stack []byte
	phase := 0
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if warning != "" {
		// Both warnings are emitted before initialization by the pinned jar.
		line := map[string]string{
			"constraints": "Warning: Declaring state or action constraints during liveness checking is dangerous: Please read section 14.3.5 on page 247 of Specifying Systems (https://lamport.azurewebsites.net/tla/book.html) and optionally the discussion at https://discuss.tlapl.us/msg00994.html for more details.",
			"singleton":   "Warning: The sets Acceptor, and Value have been defined to be a symmetry set but contain less than two elements.",
		}[warning]
		prefix := line + "\n(Use the -nowarning option to disable this warning.)\n"
		start := strings.Index(text, "\nStarting... (")
		if strings.HasPrefix(text, "Starting... (") {
			start = 0
		}
		pos := strings.Index(text, "\n"+prefix)
		if line == "" || start < 0 || pos <= start || pos >= strings.Index(text, "\nComputing initial states...") || strings.Count(text, prefix) != 1 {
			return nil, errors.New("missing reviewed warning")
		}
		text = strings.Replace(text, prefix, "", 1)
	}
	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			continue
		}
		if len(stack) == 0 {
			switch {
			case phase == 0:
				if strings.HasPrefix(line, "Starting... (") {
					phase = 1
				}
				continue
			case phase == 1 && line == "Computing initial states...":
				phase = 2
				continue
			case phase == 2 && strings.HasPrefix(line, "Finished computing initial states: "):
				phase = 3
				continue
			case phase == 3 && (strings.HasPrefix(line, "Error: ") || line == "Model checking completed. No error has been found."):
				return events, nil
			case phase == 3 && (strings.HasPrefix(line, "Progress(") || strings.HasPrefix(line, "Checking ") || strings.HasPrefix(line, "Finished checking temporal properties in ")):
				continue
			case phase == 1 && strings.HasPrefix(line, "Implied-temporal checking--"), phase == 2 && strings.HasPrefix(line, "Computed ") && strings.HasSuffix(line, " initial states..."):
				continue
			}
		} else {
			event.WriteByte('\n')
		}
		if expectedPhase != "" && expectedPhase != [4]string{"", "startup", "initial", "exploration"}[phase] {
			return nil, errors.New("unexpected output phase")
		}
		event.WriteString(line)
		quoted := false
		for i := 0; i < len(line); i++ {
			c := line[i]
			if quoted && c == '\\' {
				i++
				continue
			}
			if c == '"' {
				quoted = !quoted
				continue
			}
			if quoted {
				continue
			}
			if c == '<' || c == '>' {
				if i+1 == len(line) || line[i+1] != c {
					continue
				}
				i++
			}
			if k := strings.IndexByte("([{<", c); k >= 0 {
				stack = append(stack, ")]}>"[k])
			} else if strings.IndexByte(")]}>", c) >= 0 {
				if len(stack) == 0 || stack[len(stack)-1] != c {
					return nil, errors.New("ambiguous event")
				}
				stack = stack[:len(stack)-1]
			}
		}
		if quoted || len(stack) > 64 || event.Len() > 1<<20 || len(events) >= 1<<16 {
			return nil, errors.New("invalid event")
		}
		if len(stack) == 0 {
			events = append(events, event.String())
			event.Reset()
		}
	}
	return nil, errors.New("incomplete output phase")
}
