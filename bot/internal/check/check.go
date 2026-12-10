// Package check rejects generated posts before they are published.
package check

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
)

var eucjp = japanese.EUCJP.NewEncoder()

// JapanesePost validates a Japanese thread post: length bounds, no links or mentions, and no
// foreign-script leakage (Hangul, Cyrillic, Thai, Arabic, accented Latin such as Vietnamese, or
// Han characters outside JIS such as simplified Chinese).
func JapanesePost(s string, maxRunes int) error {
	n := utf8.RuneCountInString(s)
	if n < 10 {
		return fmt.Errorf("too short (%d)", n)
	}
	if n > maxRunes {
		return fmt.Errorf("too long (%d > %d)", n, maxRunes)
	}
	if !strings.ContainsFunc(s, isKana) {
		return fmt.Errorf("no kana: not Japanese")
	}
	// Links and mentions never belong in a mascot post; they are the payoff of a prompt injection.
	lower := strings.ToLower(s)
	for _, p := range []string{"http", "www.", "@", "＠"} {
		if strings.Contains(lower, p) {
			return fmt.Errorf("link or mention %q", p)
		}
	}
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Hangul, unicode.Cyrillic, unicode.Thai, unicode.Arabic):
			return fmt.Errorf("foreign script %q", r)
		case isAccentedLatin(r):
			return fmt.Errorf("accented latin %q", r)
		case unicode.Is(unicode.Han, r):
			if _, err := eucjp.String(string(r)); err != nil {
				return fmt.Errorf("non-JIS han %q", r)
			}
		}
	}
	return nil
}

func isKana(r rune) bool { return unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) }

// isAccentedLatin catches Vietnamese and other European leakage; full-width letters are allowed.
func isAccentedLatin(r rune) bool {
	return r > unicode.MaxASCII && !(r >= 0xFF00 && r <= 0xFFEF) && unicode.Is(unicode.Latin, r)
}
