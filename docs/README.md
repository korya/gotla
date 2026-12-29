# Maintaining the gotla documentation

Update the guide that owns the decision or procedure. The [agent guide](../AGENTS.md#documentation-index) indexes every document in this directory.

## When to update each guide

| What changed | Where to update it |
| --- | --- |
| The user approved a new requirement or changed a release target | [Product requirements](product.md). Keep existing `TLA-NNN` IDs stable. Give each new criterion a unique ID and a testable outcome. |
| A component gained a responsibility, dependency or interface | [Architecture](architecture.md). Explain the boundary and how to test it independently. |
| A milestone changed scope, order or status | [Implementation plan](plan.md). Link the relevant blueprint and evidence. |
| A milestone needs a detailed implementation plan | [Milestone blueprints](milestones/). Describe the steps, risks and completion criteria. |
| The supported language subset, local checks or comparison commands changed | [Development guide](development.md). Try the commands from the repository root. |
| A PR can affect the checker | Follow the [TLC agreement checklist](compatibility.md#compare-a-checker-pr). Include both scores in the PR description and refresh the [README](../README.md#compatibility-results) in that PR. |
| A CLI outcome or an end-to-end scenario changed | [Acceptance suite](acceptance.md). Update the corresponding tests and fixtures together. |
| Release preparation, qualification, publishing or recovery changed | [Release procedure](release.md). Keep the [release instructions](../AGENTS.md#releases) in sync. |
| Users need a new example or migration instructions | [Project README](../README.md) and [changelog](../CHANGELOG.md). Distinguish the released version from the development build. |
| A comparison produced new evidence | [Experiment reports](../experiments/README.md). Identify the revisions, inputs and measurement conditions. Link the results from the relevant guide. |

## Keep decisions and evidence separate

- If the implementation disagrees with an approved requirement, flag the discrepancy. Confirm any change to the requirement with the user.
- Link to the current requirement when citing a release limit. Keep the original conditions and results in historical reports.
- Use absolute dates such as `2026-12-17` for dated evidence. Keep private inputs, logs and evidence outside the repository.

## When to add a file

Extend an existing guide when it already answers the same question. Keep one-off task notes in the conversation. Put exploratory measurements under `experiments/` once they inform a decision.

Use lowercase names with hyphens. Follow [milestone-6.5.md](milestones/milestone-6.5.md) for numbered blueprints and [quantified-fairness.md](milestones/quantified-fairness.md) for focused changes.

Add each new guide to the [documentation index](../AGENTS.md#documentation-index) with a reason to open it. Prefer links to headings over line numbers. Check incoming links when renaming a file or heading.
