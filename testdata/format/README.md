# Formatter examples

Each `Name.input.tla` and `Name.variant.input.tla` must produce exactly the bytes in `Name.expected.tla`. For example, [compact](NestedUpdate.input.tla) and [wrapped](NestedUpdate.wrapped.input.tla) versions of the same update share [one expected layout](NestedUpdate.expected.tla).

Review the expected file against [TLA-019 and TLA-020](../../docs/product.md#tla-019-formatting-style-and-source-previews). Write it independently of the formatter. Include a second input when two layouts should converge. Keep separate expectations when changing columns changes the meaning of a list, or when comments, protected text or line endings must differ.

| Scenario | Examples to start with |
| --- | --- |
| Modules, declarations and substitution | Imports, Assumptions, Instances, Replace, Alias |
| Actions, temporal properties and fairness | Temporal, Primed, Enabled, Stuttering, Weak, Strong, LeadsTo |
| Sets, sequences, records and functions | Empty, TupleBound, Image, Arity, NestedSet, Projection, NestedUpdate |
| Nesting and column-sensitive logic | Lists, NestedPredicates, NestedIf, Bullets, Alternatives, AssumeList |
| Operators whose spacing affects tokenization | Operators, Negation, Range, HigherOrder, Selector |
| Proofs and scoped names | StructuredProof, Sequent, ProofDefs, ProofList, Omitted |
| Comments, annotations and protected source | Comments, Annotation, NestedComment, Translation, Companion |
| Strings, Unicode and width boundaries | Escapes, Delimiters, Unicode, Width79, Width80, Width81, Width120 |

[Engine tests](../../internal/format/render_test.go) check the exact output, parsed structure, second pass and coverage of syntax kinds. The [CLI tests](../../cmd/gotla/format_test.go) run preview, check and write against disposable copies. They also exercise invalid bytes, incomplete syntax and uncertain translation boundaries. The [model tests](../../cmd/reference/format_models_test.go) repeat the offline checks and counterexample replay on staged projects.

See [testing instructions](../../docs/development.md#test-the-formatter) for the independent public survey. Some examples here deliberately use unresolved names. Formatting needs only syntax.
