// SPDX-License-Identifier: BSD-2-Clause

package junit

import (
	"strings"
	"unicode/utf8"
)

// sanitize makes s safe to put in an XML 1.0 document:
//
//   - ANSI escape sequences (colours, cursor movement) are removed;
//   - each invalid UTF-8 byte, and each character XML 1.0 doesn't allow (most control
//     characters, U+FFFE, U+FFFF), becomes U+FFFD.
func sanitize(s string) string {
	if isClean(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			if n := csiLength(s[i:]); n > 0 {
				i += n
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || !validXMLRune(r) {
			r = utf8.RuneError
		}
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// isClean reports whether sanitize would return s unchanged.
func isClean(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || !validXMLRune(r) {
			return false
		}
		i += size
	}
	return true
}

// validXMLRune reports whether r is allowed in an XML 1.0 document.
func validXMLRune(r rune) bool {
	switch {
	case r == '\t' || r == '\n' || r == '\r':
		return true
	case r >= 0x20 && r <= 0xD7FF:
		return true
	case r >= 0xE000 && r <= 0xFFFD:
		return true
	case r >= 0x10000 && r <= 0x10FFFF:
		return true
	}
	return false
}

// csiLength returns the length of the ANSI control sequence at the start of s
// (ESC "[" parameters intermediates final), or 0 if there isn't a complete one.
func csiLength(s string) int {
	if len(s) < 3 || s[0] != 0x1b || s[1] != '[' {
		return 0
	}
	i := 2
	for i < len(s) && s[i] >= 0x30 && s[i] <= 0x3f { // parameter bytes: 0-9 : ; < = > ?
		i++
	}
	for i < len(s) && s[i] >= 0x20 && s[i] <= 0x2f { // intermediate bytes
		i++
	}
	if i < len(s) && s[i] >= 0x40 && s[i] <= 0x7e { // final byte
		return i + 1
	}
	return 0
}
