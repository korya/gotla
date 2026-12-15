# Reproducing the Milestone 1 probes

These disposable experiments informed the [blueprint](../../docs/milestones/milestone-1.md). They establish feasibility on an Apple M4 Max running macOS 26.5.1 with Go 1.27.5. They supply no release measurements.

## Reference runs

Use the [21 architecture cases](../architecture/probes.md#tlc-examples), the seven cases below and both [public workloads](../../docs/product.md#tla-006-performance). Include the pinned public dependencies. Use a fresh working directory for each invocation. Run each case twice per tool with a 35-second timeout. Keep output, diagnostics and exit status separately.

| Artifact | SHA-256 of the file used |
| --- | --- |
| TLA+ Tools v1.7.4 JAR | `936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88` |
| Manyan 0.23.0 executable | `b1baebd1a32e9fc489ee3c41263dae5eba22938afe012cdcee82eda4e735ffde` |
| everystate 0.4.6 executable | `31e0ee7cd61d87d0d387312bc2459e7343d814831485c56a4870e9889f1edd9d` |

Use Temurin 21.0.13.1+2 for TLC. Set `ROOT` to the module name without its extension and `CFG` to the configuration filename. Each line below represents a separate process.

```sh
java -XX:+UseParallelGC -cp "$JAR" tlc2.TLC -workers 1 -config "$CFG" "$ROOT"
manyan -workers 1 -config "$CFG" "$ROOT"
everystate -workers 1 -config "$CFG" "$ROOT"
```

### Additional fixtures

Save the following as `Terminal.tla`. Put `INIT Init`, `NEXT Next` and `INVARIANT BooleanState` on separate lines in `Terminal.cfg`. Copy it to `Allow.cfg` and append `CHECK_DEADLOCK FALSE`.

```tla
---- MODULE Terminal ----
VARIABLE x
Init == x = FALSE
Next == ~x /\ x' = TRUE
BooleanState == x \in BOOLEAN
====
```

Save the next module as `Switch.tla`. Keep the translation intact. Each configuration starts with `SPECIFICATION Spec` and uses one check.

| Configuration | Check |
| --- | --- |
| `Pass.cfg` | `INVARIANT TypeOK` |
| `Switch.cfg` | `INVARIANT NeverSet` |
| `Stutter.cfg` | `PROPERTY Termination` |

```tla
---- MODULE Switch ----
(* --algorithm SwitchOnce
variables flag = FALSE;
begin
  SetFlag: flag := TRUE;
end algorithm; *)
\* BEGIN TRANSLATION (chksum(pcal) = "2dda068" /\ chksum(tla) = "d625d7e3")
VARIABLES flag, pc

vars == << flag, pc >>

Init == (* Global variables *)
        /\ flag = FALSE
        /\ pc = "SetFlag"

SetFlag == /\ pc = "SetFlag"
           /\ flag' = TRUE
           /\ pc' = "Done"

(* Allow infinite stuttering to prevent deadlock on termination. *)
Terminating == pc = "Done" /\ UNCHANGED vars

Next == SetFlag
           \/ Terminating

Spec == Init /\ [][Next]_vars

Termination == <>(pc = "Done")

\* END TRANSLATION
NeverSet == ~flag
TypeOK == flag \in BOOLEAN
====
```

Use the architecture's Counter module with `Wrong.cfg` containing `INIT Init` and `NEXT Missing` on separate lines. Use its `Bounded.cfg` for the following malformed `Syntax.tla`.

```tla
---- MODULE Syntax ----
VARIABLE x
Init == x = )
====
```

### Observed exit codes

Both rounds returned the same codes for each tool. The first diagnostic summary also repeated within each tool. The probe compared the first 48 characters of the first error line or the success marker. This check alone cannot verify a verdict.

| Root | Configuration | TLC | Manyan | everystate |
| --- | --- | ---: | ---: | ---: |
| Inner | `Layout.cfg` | 151 | 151 | 12 |
| Outer | `Layout.cfg` | 0 | 0 | 0 |
| Clip | `Clip.cfg` | 0 | 0 | 0 |
| Clip | `Invariant.cfg` | 12 | 12 | 12 |
| Clip | `Action.cfg` | 13 | 13 | 13 |
| Counter | `Bounded.cfg` | 0 | 0 | 0 |
| Counter | `BelowTwo.cfg` | 12 | 12 | 12 |
| Counter | `NoWrap.cfg` | 13 | 13 | 13 |
| Counter | `Report.cfg` | 0 | 0 | 0 |
| Bad | `Bad.cfg` | 75 | 75 | 75 |
| Mixed | `Correct.cfg` | 0 | 0 | 0 |
| Mixed | `WrongStart.cfg` | 13 | 13 | 13 |
| Mixed | `WrongStep.cfg` | 13 | 13 | 13 |
| Mixed | `NoFair.cfg` | 13 | 13 | 13 |
| Quiet | `Quiet.cfg` | 13 | 13 | 13 |
| Progress | `BaseFALSE.cfg` | 13 | 13 | 13 |
| Progress | `BaseTRUE.cfg` | 13 | 13 | 13 |
| Progress | `WeakFALSE.cfg` | 13 | 13 | 13 |
| Progress | `WeakTRUE.cfg` | 0 | 0 | 0 |
| Progress | `StrongFALSE.cfg` | 0 | 0 | 0 |
| Progress | `StrongTRUE.cfg` | 0 | 0 | 0 |
| Terminal | `Terminal.cfg` | 11 | 11 | 11 |
| Terminal | `Allow.cfg` | 0 | 0 | 0 |
| Switch | `Pass.cfg` | 0 | 0 | 0 |
| Switch | `Switch.cfg` | 12 | 12 | 12 |
| Switch | `Stutter.cfg` | 13 | 13 | 13 |
| Counter | `Wrong.cfg` | 151 | 151 | 151 |
| Syntax | `Bounded.cfg` | 150 | 150 | 150 |
| EWD840 | `EWD840.cfg` | 0 | 0 | 0 |
| MCPaxos | `MCPaxosTiny.cfg` | 0 | 0 | 0 |

Check the following facts independently of exit status.

- Each Report run emitted the unique values `0`, `1` and `2` and counted three distinct states.
- Each NoWrap trace followed `0 → 1 → 2 → 0`. The last transition violates the property.
- In WeakFALSE, TLC and Manyan alternated the turn twice before returning to the start. Everystate alternated four times. All kept `done` false. Check that the loop ticks and includes a turn with service disabled.
- Restrict the loop to its final state. The clock then violates weak fairness. Alternatively, enable service continuously and the original loop violates weak fairness for service.
- Each Switch termination trace repeated the initial state with `flag = FALSE` and `pc = "SetFlag"`.
- All tools counted 302 distinct states for EWD840 and 3,921 for Paxos.

## Package and workflow probes

Use the [disposable Go module](../architecture/probes.md#package-isolation). Run these commands at its root before adding the forbidden import.

```sh
go test -count=1 -json -run '^$' -bench BenchmarkDoesNotExist ./internal/format
go test -count=1 -json -run '^$' -bench . -benchmem -benchtime=1x ./internal/format
go list -deps -test -json ./...
```

Both tests exit successfully. Only the second emits a measured row for `BenchmarkRender`. Import the helper from `format_test` instead of production code. Look for the helper under the external test variant. The production graph remains clean.

The draft below passed `actionlint ci.yml` with actionlint 1.7.12. This syntax probe uses tags and omits reference downloads. The implementation must pin action commits and supply the developer commands and tools.

```yaml
name: CI
on:
  pull_request:
  push:
    branches: [master]
  workflow_dispatch:
permissions:
  contents: read
jobs:
  tests:
    runs-on: macos-15
    timeout-minutes: 15
    steps:
      - uses: actions/checkout@v5
        with:
          persist-credentials: false
      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
          cache: false
      - run: test -z "$(gofmt -l .)"
      - run: go vet ./...
      - run: go run ./cmd/checkci
  references:
    if: github.event_name != 'pull_request' && github.ref == 'refs/heads/master'
    runs-on: macos-15
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@v5
        with:
          persist-credentials: false
      - uses: actions/setup-go@v6
        with:
          go-version-file: go.mod
          cache: false
      - run: go run ./cmd/reference verify -suite public
```

## Peak resident memory

Save the following two snippets separately as `rss.go` and `measure.go`. The first touches every allocated byte and reports its own peak. The second reports elapsed nanoseconds, peak resident bytes and exit code after the child exits.

```go
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"syscall"
)

func main() {
	n, _ := strconv.Atoi(os.Args[1])
	a := make([]byte, n<<20)
	for i := range a {
		a[i] = byte(i)
	}
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	fmt.Println(u.Maxrss)
	runtime.KeepAlive(a)
}
```

```go
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	c := exec.Command(os.Args[1], os.Args[2:]...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	start := time.Now()
	_ = c.Run()
	elapsed := time.Since(start)
	if c.ProcessState == nil {
		os.Exit(2)
	}
	fmt.Fprintf(os.Stderr, "OBS %d %d %d\n", elapsed.Nanoseconds(), c.ProcessState.SysUsage().(*syscall.Rusage).Maxrss, c.ProcessState.ExitCode())
}
```

```sh
go build -o rss rss.go
go build -o measure measure.go
./measure ./rss 32 >rssout 2>rssobs
/usr/bin/time -l ./rss 32 >timeout 2>timeobs
```

The direct child and system measurements came from separate runs. Expect variation in runtime overhead.

| Run | Child self-report in bytes | Peak at exit in bytes |
| --- | ---: | ---: |
| Go parent | 38,912,000 | 38,944,768 |
| System time | 38,682,624 | 38,715,392 |

## Comparison arithmetic

Run this Python 3 probe to check the inclusive boundary and seven rejection cases. It assumes passing verdicts and uses integers for workload identities. The full harness must also check provenance, witness validity and completed checks.

```python
from statistics import median


def compare(suite, reference, candidate):
    if len(suite) != 4 or len(set(suite)) != 4:
        return False
    for key in suite:
        for tool in reference, candidate:
            trials = tool.get(key, [])
            if len(trials) != 5:
                return False
            if any(v != "pass" or min(t, m) <= 0 for v, t, m in trials):
                return False
        for metric in 1, 2:
            actual = median(row[metric] for row in candidate[key])
            limit = median(row[metric] for row in reference[key])
            if 10 * actual > 11 * limit:
                return False
    return True


def samples(time, memory):
    return {key: [("pass", time, memory)] * 5 for key in suite}


suite = range(4)
reference = samples(100, 100)
boundary = samples(110, 110)
assert compare(suite, reference, boundary)
assert not compare([], {}, {})
for invalid in [
    samples(111, 90),
    samples(90, 111),
    {},
    {**boundary, 0: boundary[0][:4]},
    {**boundary, 0: [("unknown", 1, 1)] + boundary[0][1:]},
    {**boundary, 3: samples(100, 111)[3]},
]:
    assert not compare(suite, reference, invalid)
```
