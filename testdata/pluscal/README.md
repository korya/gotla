# PlusCal reference fixtures

These inputs exercise the [pinned Java translator](../tools.json). Each `Name.input.tla` has either a reviewed `Name.expected.tla` module or a `Name.error.txt` diagnostic. The reference driver stages the file as `Name.tla`. It ignores the trailing space on Java's closing marker when comparing the reviewed modules. It compares the complete generated body and requires byte equality on the second translation.

| Examples | What to check |
| --- | --- |
| SwitchP, SwitchC, FairSwitch | Equivalent syntaxes, plus a fairness change that preserves the algorithm checksum |
| Calls, Countdown | Default initialization, stack restoration and recursive continuation labels |
| Names | Only the left process has its conflicting variable and label renamed |
| Swap | Macro expansion and simultaneous assignment |
| Workers | Strong process fairness and an excluded label |
| Broken, DoubleWrite, MissingLabel | Missing brace, missing step boundary and invalid jump |
| Unicode | This Java version rejects the accented character inside a PlusCal string |

The Java observations describe this pinned version. Review unsupported inputs before making them product requirements.

- [catalog.json](catalog.json) pins fresh outputs for 35 [public paths](../compatibility/catalog.json). The body digest includes line boundaries. Java's body checksum omits them.
- [trees.json](trees.json) stores the raw tree lines for the eight valid examples. Preserve spacing inside JSON strings and join with LF without a final newline.
- [changed-trees.json](changed-trees.json) stores the final tree when it differs. The six other examples retain their raw tree.

Use the [survey instructions](../../docs/development.md#test-pluscal-reference-data) to verify changes. Review the original source, the Java output and the intended steps before changing an expectation. Keep gotla output separate.
