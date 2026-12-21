# PlusCal baseline on 2026-12-21

See the [final qualification](qualification.md) for CLI results, paired model checks, witness replay and the five inconclusive configurations. The sections below record each development stage.

Java translated all 35 PlusCal files in the [catalog](../../testdata/compatibility/catalog.json). The [per-file results](survey.csv) count paths, including the Toolbox copy of QueensPluscal. These measurements establish a reference for [Milestone 7.3](../../docs/milestones/milestone-7.3.md). They measure text and metadata, without establishing behavioral equivalence.

## Reproduce the comparison

Use the [public setup](../../docs/development.md#run-public-references) and [Examples checkout](../../docs/development.md#survey-tlc-compatibility). The run used Apple Silicon, gotla at `6823754` and Examples at `e49bb98`. The Java runtime and jar matched the [tool pins](../../testdata/tools.json). The jar from [v1.7.4](https://github.com/tlaplus/tlaplus/releases/tag/v1.7.4) reports PlusCal translator 1.11.

1. Verify each catalog file against its digest. Search the 430 TLA+ files for `--(?:fair\s+)?algorithm\b`. Check for an opening brace after the algorithm name, skipping whitespace. Java accepted 29 C and six P forms. Five headers include `--fair`. Process declarations can also carry fairness.
2. Make two disposable copies per path. Read UTF-8 text with line endings normalized to LF. Leave the first copy intact. Remove both translation marker lines and everything between them from the second copy.
3. In each directory run `java -cp "$JAR" pcal.trans -nocfg Module.tla` with the actual filename and closed standard input. Use the pinned Java executable. Require success and a marker pair. Repeat on the first output and compare the whole module. All 35 repeated outputs matched.
4. Compare the bodies between marker lines, excluding both lines. Regeneration kept 25 saved bodies and changed ten. All 35 fresh bodies matched regeneration. This supports using fresh outputs as references. Ask for review before replacing saved text.
5. Compare each saved checksum pair with the fresh pair. Both matched in four files, only the algorithm in two, only the translation in five and neither in three. The remaining 21 lacked a pair. Version differences or options can cause mismatches. The counts alone cannot identify manual edits.
6. Preview both the original and regenerated modules with `gotla fmt`. Compare the bytes between markers independently of gotla's scanner. Both sets had the same three failures below.

## Marker regression

The formatter changed generated lines inside both QueensPluscal files and Consensus. Java recognized `\** BEGIN TRANSLATION` and `\***** BEGIN TRANSLATION` with corresponding end markers. The [scanner](../../internal/scan/scan.go) only recognized the single-star form. The [earlier survey](../milestone-7.2/results.md) checked regions that the scanner recognized. Its structural checks could miss an omitted region.

## Controlled Switch experiments

Start from [Switch.tla](../../testdata/models/Switch.tla) without the translation. Apply each change separately and translate with the same command.

| Input | Algorithm checksum | Translation checksum |
| --- | --- | --- |
| Original | `2dda068` | `d625d7e3` |
| Four spaces on either side of the assignment operator | `2dda068` | `d625d7e3` |
| C form with braces around the algorithm and body | `2dda068` | `d625d7e3` |
| Assign FALSE instead of TRUE | `3c8cf715` | `391953e5` |
| Change the header to `--fair algorithm` | `2dda068` | `9d3fe68c` |
| Add `\* PlusCal options (-termination)` above the algorithm | `2dda068` | `9d3fe68c` |

Both final rows added `WF_vars(Next)`. The reference did not write a configuration with `-nocfg`. A matching algorithm checksum alone cannot establish that the saved fairness matches the source.

[Validator.java](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/Validator.java#L250-L293) uses CRC32 over the printed algorithm tree and over joined translation lines. The latter calculation matched all 14 regenerated bodies with checksum pairs. Java uses the default character encoding. Include non-ASCII probes when pinning UTF-8 compatibility.

## Which tree to hash

The raw parse tree gave the wrong checksum on 11 of 35 paths. In each fresh directory, remove any old `AST.tla` and run `pcal.trans -nocfg -writeAST` on the regenerated module. In this run, all 35 invocations wrote a tree and exited with status 255. Treat this as a diagnostic probe only. Require a successful ordinary translation separately.

Extract the value between the newline following `ast == ` and the newline preceding the closing rule. Preserve internal whitespace and compute CRC32 over its UTF-8 bytes. Only 24 results matched the fresh algorithm checksum. [The writer](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/trans.java#L929-L959) exports the tree before name resolution. [The validator](https://github.com/tlaplus/tlaplus/blob/v1.7.4/tlatools/org.lamport.tlatools/src/pcal/Validator.java#L231-L257) resolves conflicts and runs translation because lowering changes the tree.

SANY warned on the edited assignment in Switch. It gave no warning after changing only the original header to `--fair algorithm`. Capture diagnostics independently of exit status. A clean checksum report does not prove that the source and saved fairness agree.

## Behavioral and overwrite controls

Changing only the Switch header to `--fair algorithm` exposed a real verdict difference. Run both checkers with [Stutter.cfg](../../testdata/models/Stutter.cfg) before and after regenerating Switch. Use one TLC worker and separate working directories. Both checkers found two distinct states in both runs.

| Source checked | gotla | TLC 2.19 |
| --- | --- | --- |
| Original saved translation after the header edit | Termination violation | Temporal violation |
| Regenerated translation with weak fairness | Pass | Pass |

A body checksum can miss a meaningful edit. In the regenerated Sailfish body, remove the newline after the first label comment. This moves `VARIABLES vs, es` inside the comment. Both bodies yield `734d137a` because the Java calculation joins lines without separators. Treat the checksum as a compatibility signal. It cannot authorize replacement by itself.

## Procedure and configuration control

Java introduced `CONSTANT defaultInitValue` in three DijkstraMutex paths and in this small procedure example. Save the following as `Calls.tla` and run the same translator with `-nocfg`.

```tla
---- MODULE Calls ----
EXTENDS Naturals, Sequences
(* --algorithm Calls
variables x = 0;
procedure Inc(a)
begin
  Add: x := x + a;
       return;
end procedure;
begin
  Start: call Inc(1);
  Stop: skip;
end algorithm; *)
====
```

Both TLC and gotla rejected a configuration containing only `SPECIFICATION Spec`. The translator uses the constant to initialize the saved procedure parameter. Adding `CONSTANT defaultInitValue = Default` to the disposable configuration made both checkers pass with four distinct states. The translator must preserve the constant name so existing configurations keep working.

## Formatter fix on 2026-12-21

The corrected formatter preserved all 35 saved translations and all 35 Java-regenerated translations. The local candidate based on `6823754` had SHA256 `4bf10c316ce127314505e28583bb752572bc3706b34a868b0cc7c787769b8c55`. The survey now compares complete blocks directly from the source, independently of scanner ranges.

For each of the 70 disposable files, preview and write produced identical bytes. Every trial changed editable text and kept the generated block intact. A clean check passed and a second write preserved file identity. The offline suite passed 146 formatting inputs and 12 CLI rejection cases, plus all 82 local acceptance trials.

Java also replaced the body in six Switch probes with unusual marker spacing. The probes used two leading spaces, tabs around the first word, no space after five stars and no space between words. The last two used three spaces or a tab between words. The scanner tests cover these variations and mixed line endings.

| Full survey | Result |
| --- | --- |
| Catalog modules | 411 changed, 3 clean, 16 existing parser gaps |
| Independent SANY comparison | 348 paired, 66 inconclusive |
| Eligible whitespace variants | 1,076 converged |
| Public configurations with SANY and TLC | 35 paired |

## Permanent reference survey on 2026-12-21

The [reference driver](../../cmd/reference/translate.go) passed 35 catalog paths, eight positive fixtures and four expected errors. Fresh Java translations matched the saved-body regeneration for all 35 paths. Ten saved bodies differed from regeneration. Every successful fresh translation reproduced identical bytes on a second run. The driver checked both edited SwitchP controls against SANY and required distinct source and translation warnings.

The eight [positive examples](../../testdata/pluscal/README.md) passed SANY. The four negative examples failed at the expected locations. The driver forces UTF-8 for both Java diagnostic streams because the C locale otherwise replaces the accented character in the Unicode error. Only the catalog bodies and metadata underwent comparison on the 35 public paths. These runs do not establish a Go translator verdict.

### Trace the tree that Java checksums

The [optional probe](TreeStages.java) captured Java's serialized tree after parsing, resolving conflicts and generating the translation. Go independently recomputed CRC32 on the reviewed fixture trees. The [stage comparison](stages.py) reproduced the raw and final checksums across all 43 successful cases.

| Last change to the serialized tree | Public files | Positive fixtures |
| --- | ---: | ---: |
| Unchanged after parsing | 24 | 6 |
| Resolving name conflicts | 1 | 1 |
| Generating the translation | 10 | 1 |

Sailfish and Names illustrate renaming. In Names, renaming the first process's variable and label changed the checksum from `27bef34a` to `a9a6037e`. In Countdown, Java expanded a recursive call into assignments inside the labeled conditional. Its checksum changed from `806d0660` to `41a211c8`. These changes affect the expected serialization even when the original algorithm text stays identical.

The first probe missed the trailing `PlusCal options (wf)` directive in three DijkstraMutex paths. Reading the directive before parsing corrected all three mismatches. Keep the raw source tree immutable in Go. Derive the Java compatibility representation separately so source spans remain valid during lowering.

### Reproduce the optional probe

Run the [reference survey](../../docs/development.md#test-pluscal-reference-data) first. Supply its external output directory as `RUN`. This diagnostic experiment requires a Java compiler supporting `--release 21`. The ordinary survey uses the pinned runtime without compiling Java.

```sh
python3 experiments/milestone-7.3/stages.py "$RUN" --javac /path/to/javac
```

The script verifies the runtime and jar digests against the repository pins. It compiles the probe in temporary storage and runs one JVM per positive case. The probe reads Java's backup of each fresh input. Its option and header recognition only covers these examples. The permanent survey uses the actual Java command for parsing options.

## Native front end

On 2026-12-21 the [reference survey](../../docs/development.md#test-pluscal-reference-data) compared the Go parser and binder with the pinned Java translator. Each case records the Go observations under `Native` in the external `results.json`.

| Observation | Matched |
| --- | ---: |
| Public examples accepted with matching algorithm names | 35/35 |
| Positive fixtures accepted with matching algorithm names | 8/8 |
| Source labels in traversal order, including automatic labels | 171/171 |
| Action names after applying Java's label renames | 171/171 |
| Process fairness entries | 35/35 |
| Negative fixtures rejected for the same reason on the same line | 4/4 |

In MissingLabel, Java points to the start of `goto` at column 9. Go points to the missing target at column 14. The offline tests check the exact Go locations separately.

These checks cover selected properties of the parsed and bound trees. They leave generated TLA+ actions, final checksums and model behavior for the compiler tests. The 11 public cases where Java's raw tree differs from its final checksum are part of the [Java stage experiment](#trace-the-tree-that-java-checksums).

## Native compiler

On 2026-12-21 the native compiler produced bodies for all 35 public examples and eight positive fixtures. The survey compared constants, variables, operator names and arities, and the order of the `vars` tuple. All 43 matched. SANY accepted all 43 pairs of complete modules with their dependencies. The Go candidates omit translation markers in this experiment. Checksum compatibility remains open.

The first Quicksort candidate failed SANY. Its proof uses `a!2!2!1!(I)` to select an existential inside a loop. Moving the common program counter update inside the binding changed that path. Emitting ordered conjunction lists and sharing the continuation outside ordinary branches and bindings restored the selector. `TestActionSelectors` follows the same path through the generated tree.

### Compare reachable states

For each fixture, TLC explored both translations with one worker and `SPECIFICATION Spec`. Calls and Countdown also set `defaultInitValue = 0`. The comparison resolves DOT identifiers to concrete state labels, then checks initial states, reachable states and directed edges, including terminal self-loops.

| Fixture | States | Edges |
| --- | ---: | ---: |
| Calls | 4 | 4 |
| Countdown | 8 | 8 |
| FairSwitch | 2 | 2 |
| Names | 4 | 5 |
| Swap | 2 | 2 |
| SwitchC | 2 | 2 |
| SwitchP | 2 | 2 |
| Workers | 9 | 13 |

All eight graphs matched. The public examples received declaration and SANY checks only. SANY checks proof references and module semantics. It does not establish proof validity or behavioral equivalence.

### Check fairness separately

SwitchP, SwitchC and FairSwitch have the same state graph. Only FairSwitch guarantees termination. The offline CLI tests check this distinction for both translators. They also exercise the [TLA-013 service scenarios](../../docs/product.md#tla-013-progress-under-fairness-assumptions) with a weakly fair clock. Both PlusCal syntaxes gave the following results on the Go compiler's output.

| Service enabled | No fairness | Weak fairness | Strong fairness |
| --- | --- | --- | --- |
| Continuously | Violation | Pass | Pass |
| Intermittently | Violation | Violation | Pass |

### Reproduce the compiler experiments

Set `RUN` to the directory printed by the [reference survey](../../docs/development.md#test-pluscal-reference-data). Use the survey's Examples checkout, [TLAPM](https://github.com/tlaplus/tlapm/tree/3d9a552eaa963ed13473bdbe2313bc5dfdb31833) and [CommunityModules](https://github.com/tlaplus/CommunityModules/tree/1208ecff78e617762ca5d85d2bcdd75a06cc7a13). Supply the checkout roots below. Both scripts verify the Java and TLC pins and run in disposable directories.

```sh
python3 experiments/milestone-7.3/modules.py "$RUN" "$EXAMPLES" "$TLAPM/library" "$COMMUNITY/modules"
python3 experiments/milestone-7.3/graphs.py "$RUN"
```

## Translation workflow

On 2026-12-21 the native algorithm checksum matched the pinned Java translator on all 43 positive inputs. A separate byte comparison against the [final Java trees](#trace-the-tree-that-java-checksums) also matched on all 43. Preserve expression line breaks and the exact serialization of expanded control flow. Java can retain nested program counter updates in the tree it checksums even when it discards the same updates at the outer level.

Use the [survey](../../docs/development.md#test-pluscal-reference-data) output as `RUN`. Build the CLI from the same checkout. This experiment invokes the executable with an empty search path and operates on disposable copies.

```sh
go build -o bin/gotla ./cmd/gotla
python3 experiments/milestone-7.3/author.py "$RUN" "$EXAMPLES" bin/gotla
```

| Input | Passed |
| --- | ---: |
| Public examples with saved translations | 35/35 |
| Same examples after removing the saved block | 35/35 |
| Positive fixtures without a saved block | 8/8 |

The experiment compares preview with the compiled body, verifies enabled checksums, checks drift and confirms writes reproduce preview bytes. For changed saved bodies it verifies refusal without replacement consent. Legacy markers keep their spelling and missing fields. The body checksum uses the emitted lines. Java and Go can render different whitespace.

### Tail calls

An additional differential test called `G(1)`, changed its local `y` from 5 to 8 and transferred control to `F` immediately before returning. Java restored `y` but retained the outgoing parameter `b = 1`. The first Go implementation restored both. After correcting the transfer, TLC found the same five states and five directed edges on both outputs. The [CLI regression](../../cmd/gotla/translate_test.go) checks the terminal parameter, local, callee parameter and empty stack together.

These results cover the surveyed inputs. They do not establish checksum equivalence for every possible algorithm. A matching algorithm checksum can miss a fairness change. Use `translate --check` to compare the regenerated module with the saved bytes.

## Saved translation checks

The survey inspected 35 public translations and eight fixtures generated by pinned Java. Both checksums matched on all 43. Four invalid fixtures still produced the expected rejections. The [executable tests](../../cmd/gotla/saved_test.go) exercise the saved model separately from the translator.

Changing only the Switch algorithm preserved the saved violation and trace. Editing the saved action changed the verdict. Adding fairness left both checksums unchanged and the saved model still admitted a stuttering loop. The native byte comparison caught the edit.

In [Sailfish](author.py), removing the newline after a label comment hides the following variable declaration. Both versions have body CRC32 `734d137a`. On the edited file, `translate --check` exited 1 and `--write` exited 2 without changing the file. The Java and native renderings can differ even before editing. The Switch test isolates drift from a previously identical native preview.

### Inspection cost

Apple M4 Max, macOS, one worker. Compare the step 5 executable with step 6 using `check testdata/models/NAME.tla --config testdata/models/CONFIG.cfg --workers 1 --json`. Alternate executable order, discard three warmup pairs and take the median of 25 pairs per workload. Measure user plus system CPU and peak RSS with `wait4` and elapsed time around process launch and wait. Redirect stdout to the null device.

| Model and configuration | CPU ms before → after | Elapsed ms before → after | Peak MiB before → after |
| --- | ---: | ---: | ---: |
| Counter / Bounded | 2.506 → 2.580 | 3.397 → 3.385 | 5.969 → 5.922 |
| Switch / Pass | 2.548 → 2.614 | 3.439 → 3.556 | 5.906 → 6.188 |

Process startup dominates these short runs. The timing differences are too small to attribute to inspection alone. To isolate inspection, run the following command.

```sh
go test ./internal/pluscal -run '^$' -bench '^BenchmarkInspect' -benchmem -benchtime=200ms -count=5
```

Median inspection took 2.16 µs with zero allocations for about 4 KB of plain source. Countdown with enabled metadata took 47.93 µs and 430 allocations (about 89 KB allocated per inspection). This cost occurs once per loaded file, outside state exploration.
