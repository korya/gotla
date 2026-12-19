# Why DijkstraMutex stays open

All three tools passed the four-process safety model. TLC found two fewer distinct states in both runs with fingerprint index 89. A separate search that stored every state in full agreed with gotla and Manyan.

| Run | Fingerprint index | Seed | Distinct states | Generated states |
| --- | ---: | ---: | ---: | ---: |
| TLC 1 | 89 | -387214775829867238 | 33,288,510 | 146,157,708 |
| TLC 2 | 7 | -7600619492975994538 | 33,288,512 | 146,157,716 |
| TLC 3, repeat first run | 89 | -387214775829867238 | 33,288,510 | 146,157,708 |
| TLC 4, change only the index | 114 | -387214775829867238 | 33,288,512 | 146,157,716 |
| Gotla, both runs | | | 33,288,512 | Unreported |
| Manyan | | | 33,288,512 | 146,157,716 |
| Full state search | | | 33,288,512 | 146,157,716 |

With the same seed, changing only the fingerprint index changed both counts. These runs establish sensitivity to that setting. They do not isolate the exact cause.

The [first survey](README.md#new-repeatable-comparisons) found no count difference. Its two completed TLC runs used indices 114 and 38. The [new trials](refresh-trials.csv) include both default and controlled runs. The [survey](refresh.md#repeatable-comparisons) keeps the safety agreement separate from the state count comparison.

## Repeat the TLC checks

Use the [survey staging procedure](refresh.md#reproduction) with the extended library profile and TLC `5a47802`. The [Toolbox module](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/dijkstra-mutex/DijkstraMutex.toolbox/Safety-4-processors/MC.tla) binds four processes and selects `MutualExclusion`. The [configuration](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/dijkstra-mutex/DijkstraMutex.toolbox/Safety-4-processors/MC.cfg) selects the specification and invariant.

Run each command in a fresh copy of the staged directory. Set `JAVA` and `TLC_JAR` to absolute paths.

```sh
"$JAVA" -Xmx2g -XX:+UseParallelGC -Djava.io.tmpdir="$PWD" -cp "$TLC_JAR" tlc2.TLC \
    -fp 89 -seed -387214775829867238 -workers 1 -config MC.cfg MC
```

```sh
"$JAVA" -Xmx2g -XX:+UseParallelGC -Djava.io.tmpdir="$PWD" -cp "$TLC_JAR" tlc2.TLC \
    -fp 114 -seed -387214775829867238 -workers 1 -config MC.cfg MC
```

## Count states using full equality

This standalone Go program implements the [translated actions](https://github.com/tlaplus/Examples/blob/e49bb98b42b19f73a9b9f449e6b6563a44156406/specifications/dijkstra-mutex/DijkstraMutex.tla#L96-L207) by hand. The map compares all five state variables for equality. The program checks mutual exclusion and requires every process to enable a step in each reachable state. It counts the four initial states and every explicit successor, including duplicates.

Reversing the order of initial states, processes and `Li4b` choices reproduced all 89 rows of counts. The control covers only this safety model. It does not check fairness, parse TLA+ or identify which states account for the difference. It adds no independent verification credit to the frozen survey.

Save the Go block as `main.go` and run `go run main.go` with Go 1.27. Allow enough memory for over 33 million keys. Each line gives the depth, layer size, cumulative distinct count and cumulative generated count. The last line should read `89,24,33288512,146157716`.

```go
package main

import "fmt"

const (
	Li0 = iota
	Li1
	Li2
	Li3a
	Li3b
	Li3c
	Li3d
	Li4a
	Li4b
	cs
	Li5
	Li6
	ncs
)

const (
	all = 15 // Four processes, one bit each.
	set = 16 // A set has this tag, even when empty.
)

// A temp is initially zero. Process names are 1..4. Sets are 16..31.
type state struct {
	b, c, k  byte
	pc, temp [4]byte
}

func steps(s state, i int, emit func(state)) {
	bit := byte(1 << i)
	switch s.pc[i] {
	case Li0:
		s.b &^= bit
		s.pc[i] = Li1
	case Li1:
		if s.k == byte(i+1) {
			s.pc[i] = Li4a
		} else {
			s.pc[i] = Li2
		}
	case Li2:
		s.c |= bit
		s.pc[i] = Li3a
	case Li3a:
		s.temp[i] = s.k
		s.pc[i] = Li3b
	case Li3b:
		if s.b&(1<<(s.temp[i]-1)) != 0 {
			s.pc[i] = Li3c
		} else {
			s.pc[i] = Li3d
		}
	case Li3c:
		s.k = byte(i + 1)
		s.pc[i] = Li3d
	case Li3d:
		s.pc[i] = Li1
	case Li4a:
		s.c &^= bit
		s.temp[i] = set | (all &^ bit)
		s.pc[i] = Li4b
	case Li4b:
		if s.temp[i] == set {
			s.pc[i] = cs
			break
		}
		for j := range 4 {
			other := byte(1 << j)
			if s.temp[i]&other == 0 {
				continue
			}
			next := s
			next.temp[i] &^= other
			if s.c&other == 0 {
				next.pc[i] = Li1
			}
			emit(next)
		}
		return
	case cs:
		s.pc[i] = Li5
	case Li5:
		s.c |= bit
		s.pc[i] = Li6
	case Li6:
		s.b |= bit
		s.pc[i] = ncs
	case ncs:
		s.pc[i] = Li0
	default:
		panic("invalid label")
	}
	emit(s)
}

func main() {
	seen := make(map[state]struct{}, 1<<25)
	var layer, next []state
	generated := 0
	add := func(s state) {
		generated++
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			next = append(next, s)
		}
	}
	for k := byte(1); k <= 4; k++ {
		add(state{b: all, c: all, k: k})
	}
	for depth := 1; len(next) > 0; depth++ {
		layer, next = next, layer[:0]
		for _, s := range layer {
			inside := 0
			for i, label := range s.pc {
				if label == cs {
					inside++
				}
				before := generated
				steps(s, i, add)
				if before == generated {
					panic("disabled process")
				}
			}
			if inside > 1 {
				panic("mutual exclusion failed")
			}
		}
		fmt.Printf("%d,%d,%d,%d\n", depth, len(layer), len(seen), generated)
	}
}
```
