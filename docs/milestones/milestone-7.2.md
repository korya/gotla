# Milestone 7.2. Format TLA+ safely

Build a native formatter that verifies structure and byte stability before previewing, checking or saving a module. The approved defaults appear below.

## Approach summary

The application reads one source snapshot and parses it without loading imports or a configuration. The formatter converts the tree into a document whose renderer chooses line breaks deterministically. The verifier compares the original and reparsed candidate, including comment placement and protected bytes. A second render must reproduce the candidate exactly, even when the input already looks formatted.

The extra parse and render cost time but catch unsafe edits before users see them. This relies on the existing parser preserving grouping and the scanner identifying protected regions. A permanent harness checks those assumptions against independent references. Validation, model checking and result publication keep their existing behavior.

## Out of scope

Defer batch traversal, configurable styles, editor integration, configuration formatting, grammar completion and PlusCal translation. Preserve existing translations without regenerating them. Java stays in development tests. The parser can reject inputs outside its supported subset.

## Plan

### 1. Establish the verifier and reviewed corpus

Add reviewed input, expected output and deliberate corruption pairs under `testdata/format/`. Use `internal/verify.Compare(before, after *syntax.Tree) error` as the independent judge. Return the first mismatch with source context. Test it before writing a renderer.

- Compare ordered roots, child structure, kinds, token intervals, head indices, spelling, parentheses, labels and proof references. Ignore byte offsets and allocation order.
- Compare comment bytes, order and neighboring token indices. Record same-line relationships between each adjacent token or comment in a gap, including both edges. Preserve each relationship even if a group overflows. Test inline blocks, consecutive comments and file boundaries.
- Compare exact protected slices and their token boundaries, including preamble, algorithms, translation markers, checksums and trailing prose. Check marker pairing independently of layout.
- Freeze the entire suffix after the primary root’s closing token, including companions. Derive its byte offset from token `Nodes[Root].End - 1` in each tree. Compare both suffixes directly. Copy the suffix once, subsuming contained spans. Reject crossing spans. Nested terminators cannot define this boundary.
- Derive line endings from whitespace gaps outside tokens, comments and frozen spans. Recognize CRLF as one break, lone CR and LF. Verify every editable output break against the selected convention and check the final newline state independently. Test stable but incorrect normalization.
- Add a preflight check to `internal/verify` before rendering. Inspect line comments for BEGIN or END TRANSLATION after folding horizontal whitespace. Require an exact matching scanner boundary for each. Reject inconsistent, ambiguous or overlapping ranges. Keep this stricter policy local to formatting.

### 2. Build the permanent harness and exercise failure paths

Add `internal/conformance/formatting` for fixture classification, mutation and result comparison. Use `cmd/reference` for orchestration. Keep expected bytes under human review. Record the seed and minimized input for each regression.

Start with injected renderers in `internal/app/formatfile`. One changes grouping, one oscillates and one returns its input unchanged. Assert that each mode rejects both bad renderers before publishing source, reporting drift or calling the writer. Require a successful second render even on the unchanged path.

### 3. Implement the production renderer

Give `internal/layout` text, concatenation, soft and mandatory breaks, groups, nesting, alignment and verbatim spans. Keep syntax imports out. Use source order and invocation-local buffers. Measure columns like `internal/source/source.go:74–88`, including tabs and supplementary characters. Fit groups against the remaining width, including fixed trailing text. Break at prescribed points when a group cannot fit.

Implement `internal/format.Render(context.Context, *syntax.Tree) ([]byte, error)` over prepared trees. Emit original tokens in order and consume each protected interval exactly once. Keep comments in their original gaps and preserve attachment. Emit mandatory breaks after line comments. Never infer layout from editable spacing.

Cover declarations, operators, temporal formulas, actions, quantifiers, LET, CASE, records, functions, updates, tuples and proofs. Use four spaces per level and a soft 80-column target. Align siblings in each bulleted list. Allow overflow to protect grouping, comments, proofs and indivisible content. Test each syntax family against the reviewed corpus.

### 4. Connect all modes to one operation

Define request and result types in `internal/authoring`. Inject read, parse, render, compare and replace functions into `internal/app/formatfile.Operations`. Wire them in `cmd/gotla/main.go`. Keep CLI argument handling and status mapping in `internal/cli`.

```text
snapshot → parser.Parse → render C → source.New → parser.Parse
         → compare original and candidate trees
         → render candidate again → require exact equality with C
         → preview C | compare input with C | replace changed file
```

Stop on any failure or cancellation. Reject partial trees and ambiguous input. Treat invalid generated syntax, structural drift and unstable rendering as internal failures. Preserve cancellation as a distinct cause. Never retry rendering to force convergence. Return verified bytes only for preview and a change indicator for the other modes.

### 5. Guard writes and document the CLI

Add a separate replacement operation to `internal/files`. In write mode, open the final path component without following links or blocking on special files. On macOS and Linux use no-follow and nonblocking flags. On Windows inspect the opened reparse point and refuse links and non-disk handles. Fail closed where safe acquisition is unavailable.

Inspect the descriptor before reading. Reject nonregular targets and compare descriptor identity with the directory entry. Read through that descriptor. Return the source and a replacement closure capturing original identity and permissions. Keep filesystem metadata out of the engines. Repeat safe acquisition for the final comparison.

Skip unchanged saves. Stage changed bytes beside the original, preserve permissions, close successfully and clean up on failure.

Serialize cooperating writers with a per-file lock around the final comparison and rename. Use exclusive sibling lock creation, fail on contention and release only the acquired lock. Recheck target type, identity, permissions, original bytes and cancellation before rename. Abort on a detected conflict. Keep existing exclusive result creation intact.

After approval, document the selected modes, status codes and limitations in `docs/product.md`, `docs/acceptance.md`, `docs/development.md` and `README.md`. Update the planned status in `AGENTS.md` and update Unreleased in `CHANGELOG.md` in each user-visible PR per `AGENTS.md:109–118`.

### 6. Qualify the formatter

Run the harness against the pinned catalog and count every file once. Record parse failures, unsupported inputs, verified outputs and formatter failures separately. Break down unchanged and changed successes. For each eligible model, stage original and formatted copies separately with identical dependencies and configurations.

Compare SANY results and deterministic TLC verdicts, relevant properties, complete search counts and witness validity. Normalize source coordinates and allow different valid paths. Track nondeterministic cases, timeouts and missing dependencies separately. Keep private evidence outside the repository.

Run paired SANY checks for every resolvable module, even without a configuration. Record separate eligibility and results for SANY and TLC. Run SANY directly using the pinned launcher. The existing frontend report requires reviewed facts and XML export.

Require completed pairs from both tools for Counter with Bounded, Switch with Switch and both Inner and Outer with Layout. Use the modules and configurations in `testdata/models/`. Include a changed editable definition around the Switch translation. Verify that Switch still violates NeverSet and the nested lists retain opposite verdicts. Missing or inconclusive mandatory pairs block qualification.

Require all reviewed supported cases to pass, zero accepted corruptions and zero unexplained reference disagreements. Review every refusal and coverage change before expanding support. Publish coverage alongside results. No formatting speed target has been approved.

## Assumptions validated

Probes used revision `7f2228d` on Apple Silicon with Go 1.27.5. The measurements describe frontend behavior before implementation.

| Assumption | Evidence and verdict |
| --- | --- |
| Risky. Existing trees cover the whole catalog. | **Partial.** Hash-check every .tla entry in `testdata/compatibility/catalog.json` against Examples at `e49bb98`. All 430 matched. Exactly 414 parsed and reconstructed byte for byte. The other 16 failed parsing. |
| Plausible. Real inputs exercise the difficult paths. | **Confirmed.** Among parsed files, 71 contained a Proof node, 32 had a protected translation beginning with its marker and one had a companion. No parsed tree flagged ambiguity. These counts can overlap. |
| Risky. Trees and token indices alone preserve comments and protected text. | **Refuted.** Moving a trailing comment onto its own line preserved nodes and anchor 7. Changing spacing inside a translation also preserved nodes. Comparing line attachment and exact bytes distinguished these cases. |
| Risky. The scanner flags every suspicious marker. | **Refuted.** In a module ending at the terminator, one space after the comment delimiter produced one protected translation. Two spaces or a tab produced zero ranges without ambiguity. See `internal/scan/scan.go:147–166`. |
| Plausible. A second render catches oscillation missed by structure checks. | **Confirmed for a stub.** Both spacings of `A==1` produced matching nodes. A renderer alternating the two layouts failed both byte comparisons. A renderer normalizing to `A == 1` passed both. |
| Risky. Reusing the parser loses indentation changes. | **Refuted for the tested pair.** Moving the final bullet in the architecture example kept every token equal and changed the parsed nodes. Ordinary spacing around the definition operator preserved both. |
| Risky. A path check alone guards reads. | **Refuted by inspection.** The existing reader reopens by path. A macOS probe using no-follow and nonblocking flags rejected a symlink and identified a FIFO as nonregular without blocking. Test equivalent guarantees per platform before enabling writes. |
| Plausible. Independent paired checks can run without modifying a project. | **Confirmed for Counter.** Separate copies of `testdata/models/Counter.tla` with `Init == n = 0` and `Init==n=0` passed SANY. With `Bounded.cfg`, single-worker TLC generated four states and found three distinct states for each copy. |

**Falsifier.** If a known meaning change survives the full comparison, the shared frontend cannot support this design alone. The grouping probe exposed the change. The comment probe ruled out the simpler tree-only design. Repeat both as permanent negative tests before trusting a renderer.

## Project conventions to follow

- **AGENTS.md:11–16, 50–64.** Use the Go module and existing build, formatting, vet, package and local acceptance checks throughout steps 1–6.
- **AGENTS.md:32–35, 52.** Register new imports in `internal/archtest/packages.json` and independent critical benchmarks in `internal/testcheck/workloads.json` as each package lands.
- **internal/parser/parser_test.go:27,81,141.** Follow existing Go tests and prepared fixtures for steps 1–3. Reuse the scanner metadata in `internal/syntax/tree.go:71–82`.
- **internal/cli/cli_test.go:13 and cmd/gotla/main.go:40.** Use recording functions and production wiring in step 4. Extend dispatch in `internal/cli/cli.go:19–35` and check existing CLI literals in `cmd/gotla/main_test.go:324`.
- **internal/files/write.go:10–26.** Step 5 keeps exclusive creation separate. The current reader in `internal/files/read.go:12–24` follows links.
- **docs/architecture.md:545–551.** Steps 4–5 implement the proposed single-file commands and guarded replacement.
- **docs/development.md:345–354, cmd/reference/frontend.go:224 and internal/conformance/adapter/prepare.go:23.** Steps 2 and 6 reuse pinned inputs and reference launchers. Add paired orchestration separately.
- **Scope.** This local synchronous operation needs no migrations, ports, service URLs or background workers.

The history sweep found companion support in `0e72f01` and no production formatter. Existing round-trip tests reconstruct gaps from the input. They cannot establish canonical output.

## Test plan

| Layer | Required scenarios |
| --- | --- |
| Unit | Test 79, 80 and 81 columns, tabs, Unicode, long tokens, mandatory breaks, nested lists, labels, comments, protected spans and companion roots. |
| Properties | Mutate editable whitespace. Admit variants only after checking syntax, spelling, comment attachment, protected content and file conventions. Require identical output and repeat formatting twice. |
| Robustness | Fuzz raw bytes and structured expressions. Keep minimized regressions. Compare independent processes, scheduler settings and concurrent calls under race detection. |
| Integration | Inject malformed output, regrouping, lost comments, changed checksums, cancellation and oscillation. Verify zero publication and unchanged inputs in every mode. |
| End to end | Build the real executable as in `cmd/gotla/main_test.go:30–50`. Check stdout, stderr, status and unchanged inputs for preview and check. Require saved bytes to equal preview for identical input. Cover clean, changed, unsupported and invalid sources, missing imports and absent Java. |
| Filesystem | Test conflicting flags, failed stdout, symlinks, directories, competing edits, stale locks, swaps to links or FIFOs before opening, permissions, failed staging and rename. Check cleanup and unchanged file identity on a no-op. |
| Manual | Review proof-heavy diffs, algorithm boundaries and full corpus reports. Run existing validate and check scenarios, including PlusCal and result-file conflicts. |
| Performance | Benchmark layout, render, comparison and the complete operation independently. Track allocations, latency and scaling for long lines and deep nesting. |

## Risks and mitigations

Shared parser mistakes can pass self-verification. Keep independent comparisons and reject uncertain boundaries. Avoid repeated scans of long prefixes and bound traversal with cancellation checks. Measure both renders together before optimizing.

An external editor can still race the final comparison and rename. Recommend preview during concurrent editing. A crash may leave a lock behind. Document recovery after confirming no active writer. Report output failures even when a stream has already accepted some verified bytes.

## Counterfactual

**Confirmed with gaps.** Steps 1–4 cover preservation, style, canonicalization and mandatory verification under TLA-005, TLA-019 and TLA-020. Steps 4–5 preserve native operation and existing input, error and CI contracts under TLA-001, TLA-004, TLA-008, TLA-009 and TLA-016. Step 6 independently checks behavior and reruns TLA-017 and TLA-018. Translation remains in milestone 7.3. The 16 parse failures remain visible coverage gaps.

## Approved decisions

TLA-019 and TLA-020 record the approved behavior.

| Decision | Approved default |
| --- | --- |
| File scope | Accept one explicit module. Preserve everything after the primary top-level terminator verbatim, including companions. Still compare every parsed root. |
| CLI outcomes | Use 0 for success, 1 for check drift, 2 for unsupported input or cancellation, 3 for invalid input or flags and 4 for execution or verification failures. Reject combined modes. |
| Short definitions | Keep simple bodies inline when they fit. Separate multiline definitions with a blank line. |
| Nested lists | Start each nested list on a new line with four additional spaces. |
| Branching expressions | Break at branch boundaries. Keep short quantified predicates inline. |
| Records | Use one space around field operators without padding to the longest name. |
| Comments | Preserve text, token gap and side. Let a trailing note exceed the width target. |
| Proofs | Reflow recognized structures and reject unsupported proofs. Preserve labels and references. |
| Line endings | Use the first editable line ending or LF when none exists. Preserve the final newline state and every protected byte. |
