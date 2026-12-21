# PlusCal qualification on 2026-12-21

This run compares the native translator with Java on the [pinned examples](../../testdata/compatibility/catalog.json). It covers the working tree based on `6823754` on Apple Silicon. The [baseline](README.md) describes tool versions and the original translation differences.

## Source and CLI checks

| Observation | Result |
| --- | --- |
| Verified preview with an existing block | 35/35 public paths |
| Verified preview after removing the block | 35/35 public paths |
| Insertion and repeat translation on fixtures | 8/8 |
| Expected invalid inputs | 4/4 rejected |
| Plain writes refused before replacing a saved body | 35/35 |
| Explicit replacements reproduced the reviewed preview bytes | 35/35 |
| Algorithm CRC, declarations and variable order against Java | 43/43 |
| SANY on Java output and native CLI output with markers | 43/43 pairs accepted without translation warnings |
| TLC initial states, reachable states and directed edges | [8/8 fixture graphs](README.md#compare-reachable-states) |

All 35 native renderings changed at least one body byte. Java itself changed ten of the previously saved bodies. These counts measure different comparisons. The native renderer adds parentheses and changes layout, so a body checksum can change even for identical behavior. The [Switch and Sailfish controls](README.md#saved-translation-checks) show why accepting any matching checksum as proof of freshness would be unsafe.

For a manual check, preview Switch and inspect the diff. The native translation retained algorithm CRC `2dda068` and changed the body CRC from `d625d7e3` to `535040d9`.

After explicit replacement, SANY accepted the saved file and two further translations reproduced it. With Pass.cfg copied to Switch.cfg, implicit configuration passed at two states. Explicitly selecting the original NeverSet configuration produced the expected two-state violation. Stutter.cfg still produced a temporal counterexample. These checks cover TLA-005, TLA-017 and TLA-018.

The independent formatter rerun saw 411 changed files, three unchanged files and 16 parse failures. Of the 414 previews, 348 passed SANY on both sides and 66 had inconclusive baselines. All 35 [formatter model comparisons](../milestone-7.2/results.md) passed. This is a separate suite from the 35 configurations below.

## Original configurations

**All 30 conclusive configurations agreed.** Both checkers passed 29 and reported one matching violation. Five configurations remain inconclusive. This is 30/35 coverage for the selected catalog configurations.

Two SANY captures per configuration identified PlusCal dependencies in 35 of the 188 exhaustive configurations. They reach 29 distinct paths. Each trial stages fresh translations of **all** those dependencies together, keeps the original configuration and runs both checkers. For each checker, compare Java output with native output. Then compare the checkers. The [results by configuration](paired.csv) give the distinct state counts on passes, the violated property on failures and the stopping reason on incomplete runs.

For FourQueens, all four executions violated `NoSolutions`. The [independent replay](replay.go) applied the reviewed board rules to each five-state trace. TLC had discovered 40 states when it stopped. The violation does not establish a total reachable count. On passes, count agreement and matching checks give evidence of agreement on these models. Only the fixture comparison enumerates and compares complete graphs.

### Resource and reference limits

The first pass allowed 15 seconds per process. TLC used a 512 MiB heap. Gotla used a 512 MiB soft memory target and a one-million-state cap. All checks used one worker. Three TLC timeouts cleared with 75 seconds on MCReachable, MultiPaxos_MC_small and TLCSailfish1.

The pinned TLC release rejected `ALIAS` in EWD998PCal on both translations. The [alternate 1.8.0 jar](../milestone-6.5/extended/README.md) accepted the unchanged configuration and both checkers passed at 321,370 states. Java translation still used the pinned 1.7.4 jar.

Four larger retries allowed 750 seconds per process. They used a 2 GiB TLC heap, a 4 GiB Go soft memory target and a 35-million-state cap. MCBoulanger, MCLeastCircularSubstringMedium, SlushMedium and DijkstraMutex all completed on both translations. We used TLC fingerprint index 7 for both translations. The [DijkstraMutex investigation](../milestone-6.5/recheck-33/dijkstra.md) explains why counts for this example must be tied to a particular fingerprint choice.

Five configurations exceeded the first pass limits on both translations. The [earlier resource study](../milestone-6.5/recheck-33/refresh.md) also found these models expensive. We kept these runs outside the agreement count.

| Original configuration | TLC | gotla | Separate evidence for the same algorithm |
| --- | --- | --- | --- |
| MultiPaxos_MC | Timeout | Timeout | MultiPaxos_MC_small passed at 343,796 states. |
| SlushLarge | Timeout | State cap | SlushMedium passed at 9,886,336 states. |
| BPConProof | Timeout | State cap | A reduced single-ballot model exercises the Byzantine acceptor. |
| PConProof | Timeout | Timeout | A reduced single-ballot model exercises the five invariants. |
| TLCSailfish2 | Timeout | Timeout | TLCSailfish1 passed at 109,604 states. |

### Supplemental finite models

The [six wrapper models](supplement.py) cover paths absent from the 188 exhaustive configurations. The wrappers and settings live in temporary directories. Both checkers passed both translations in every row.

| Module | Scope | Distinct states |
| --- | --- | ---: |
| DijkstraMutex | Two processes, mutual exclusion | 660 |
| AddTwo | Admit x up to eight, check TypeOK | 5 |
| SumSequence | Sequences of 1 and 2 of length at most three, integer domain 0..6, invariant and termination | 64 |
| QueensPluscal | Four queens, invariants and termination under LiveSpec | 786 |
| EWD687aPlusCal | Two nodes, one pending message per link, explicit sentinel, deadlock checking disabled | 157 |
| TLCMC | Two vertices, one worker, levels 0..4, no pruning, termination | 10 |

These settings address otherwise unbounded growth, infinite sequence and level domains, and an unbounded `CHOOSE` for the EWD sentinel. The wrappers leave the translated definitions intact. Their verdicts apply only to those settings.

Two additional [single-ballot probes](paired.py) retain the original invariants. PConProof kept three acceptors and two values. Both checkers passed both translations at 149 states. BPConProof with only the ballot restriction still hit the state cap. Reducing the honest acceptors to one still left too many states with two values.

With one value, one honest acceptor and one fake acceptor, BPConProof reached 262,440 states on both translations in both checkers. Both quorum families contain the honest singleton and the pair of acceptors. TLC needed more than 75 seconds and finished with a 240-second allowance. Removing the fake acceptor reduced this probe to ten states, so the retained probe exercises the fake acceptor.

Every public source path received at least one completed four-way comparison across the catalog and eight supplemental probes. This does not establish equivalence for the five unresolved configurations or for arbitrary PlusCal.

## Reproduce the survey

Use the [reference run and pinned library checkouts](README.md#reproduce-the-compiler-experiments) and the [compatibility survey](../../docs/development.md#survey-tlc-compatibility). Set `REF` to the reference directory containing both rounds of SANY captures, survey.json and receipt.json. Set `ALT` to the TLA+ 1.8.0 jar. The runner verifies its SHA-256 before use.

Run the following Bash commands from the repository root. The scripts stage disposable copies and save logs outside the repository. The larger retries can take several minutes and run four models concurrently. A timeout on a different machine may change the coverage.

```bash
go build -o bin/gotla ./cmd/gotla
Q=experiments/milestone-7.3
OUT=$(mktemp -d)
libs=("$TLAPM/library" "$COMMUNITY/modules")
python3 -B "$Q/author.py" "$RUN" "$EXAMPLES" bin/gotla
python3 -B "$Q/modules.py" "$RUN" "$EXAMPLES" "${libs[@]}" --binary bin/gotla
python3 -B "$Q/graphs.py" "$RUN"
python3 -B "$Q/supplement.py" "$RUN" "$EXAMPLES" bin/gotla "$OUT/wrappers" "${libs[@]}"

run_pluscal_pairs() {
    local batch=$1
    shift
    python3 -B "$Q/paired.py" "$RUN" "$EXAMPLES" bin/gotla "$REF" "$OUT/$batch" "${libs[@]}" "$@"
}
run_pluscal_pairs first
run_pluscal_pairs retry --seconds 75 --only 10 12 25
run_pluscal_pairs alias --seconds 75 --only 30 --alternate-jar "$ALT"
run_pluscal_pairs large --seconds 750 --large --only 1 5 15 28
run_pluscal_pairs proofs --seconds 240 --single-ballot --only 20 22
python3 -B "$Q/score.py" "$OUT"/{first,retry,alias,large} > "$OUT/paired.csv"
diff -u "$Q/paired.csv" "$OUT/paired.csv"
python3 -B "$Q/score.py" --single-ballot "$OUT/proofs"
go run "$Q/replay.go" "$OUT/first"
go run ./cmd/reference format -candidate "$PWD/bin/gotla"
go run ./cmd/reference accept -candidate "$PWD/bin/gotla"
```

Rows use zero-based indices sorted by root module and configuration. The recorded large and proof retries used separate `--side java` and `--side go` runs in parallel. Omit that flag to run both translations in sequence. The scorer accepts separate directories for each side. It compares completed check names within gotla and compares counts across the two checkers. TLC reports the violated property on failure and a collective success on passes.
