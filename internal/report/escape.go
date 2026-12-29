package report

import (
	"fmt"
	"strings"
	"unicode"
)

// Plain keeps untrusted paths and diagnostic messages on one terminal line.
func Plain(value string) string {
	var b strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			fmt.Fprintf(&b, "\\u%04x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Markdown encodes inline markup and delimiters as inert character references.
func Markdown(value string) string {
	var b strings.Builder
	for _, r := range Plain(value) {
		if strings.ContainsRune("\\&<>`[]()*_!#|~", r) {
			fmt.Fprintf(&b, "&#%d;", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
