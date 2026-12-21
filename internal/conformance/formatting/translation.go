package formatting

import (
	"regexp"
	"slices"
)

// The pinned examples put both markers on their own lines. Check the raw
// source independently of the scanner's protected ranges. A missed marker
// must not let formatting rewrite a generated block undetected.
var translationBlock = regexp.MustCompile("(?ms)^" + markerPrefix + "BEGIN[ \\t]*TRANSLATION.*?^" + markerPrefix + "END[ \\t]*TRANSLATION[^\\r\\n]*")

const markerPrefix = "[ \\t]*\\\\\\*+[ \\t]*"

func SameTranslations(before, after string) bool {
	return slices.Equal(translationBlock.FindAllString(before, -1), translationBlock.FindAllString(after, -1))
}
