// Package check rejects generated posts before they are published.
package check

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"eventer-map-bot/internal/lang"
)

// JapanesePost validates a Japanese thread post: length bounds, no links or mentions, and no
// foreign-script leakage (Hangul, Cyrillic, Thai, Arabic, accented Latin such as Vietnamese, or
// Han characters outside JIS such as simplified Chinese).
func JapanesePost(s string, maxRunes int) error {
	if err := anyPost(s, maxRunes); err != nil {
		return err
	}
	if !strings.ContainsFunc(s, isKana) {
		return fmt.Errorf("no kana: not Japanese")
	}
	for _, r := range s {
		switch {
		case isHangul(r):
			return fmt.Errorf("foreign script %q", r)
		case isHan(r) && !lang.InJIS(r):
			return fmt.Errorf("non-JIS han %q", r)
		}
	}
	return nil
}

// Reply validates a reply written in l. Outside Japanese, words in another East Asian script pass only
// if they appear in names, the text the reply may quote event and artist names from.
func Reply(s string, maxRunes int, l lang.Lang, names string) error {
	var own, foreign func(rune) bool
	switch l {
	case lang.Korean:
		own, foreign = isHangul, func(r rune) bool { return isKana(r) || isHan(r) }
	case lang.English:
		own, foreign = isASCIILetter, func(r rune) bool { return isKana(r) || isHan(r) || isHangul(r) }
	case lang.Chinese:
		own, foreign = isHan, func(r rune) bool { return isKana(r) || isHangul(r) }
	default:
		return JapanesePost(s, maxRunes)
	}
	if err := anyPost(s, maxRunes); err != nil {
		return err
	}
	ownRunes, foreignRunes := 0, 0
	for _, r := range s {
		if own(r) {
			ownRunes++
		} else if foreign(r) {
			foreignRunes++
		}
	}
	if ownRunes <= foreignRunes {
		return fmt.Errorf("not written in %s", l)
	}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !foreign(r) }) {
		if !strings.Contains(names, w) {
			return fmt.Errorf("foreign word %q in %s", w, l)
		}
	}
	return nil
}

// anyPost holds the rules shared by every language.
func anyPost(s string, maxRunes int) error {
	n := utf8.RuneCountInString(s)
	if n < 10 {
		return fmt.Errorf("too short (%d)", n)
	}
	if n > maxRunes {
		return fmt.Errorf("too long (%d > %d)", n, maxRunes)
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
		case unicode.In(r, unicode.Cyrillic, unicode.Thai, unicode.Arabic):
			return fmt.Errorf("foreign script %q", r)
		case isAccentedLatin(r):
			return fmt.Errorf("accented latin %q", r)
		}
	}
	return nil
}

func isHangul(r rune) bool { return unicode.Is(unicode.Hangul, r) }

func isHan(r rune) bool { return unicode.Is(unicode.Han, r) }

func isASCIILetter(r rune) bool { return r <= unicode.MaxASCII && unicode.IsLetter(r) }

func isKana(r rune) bool { return unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) }

// isAccentedLatin catches Vietnamese and other European leakage; full-width letters are allowed.
func isAccentedLatin(r rune) bool {
	return r > unicode.MaxASCII && !(r >= 0xFF00 && r <= 0xFFEF) && unicode.Is(unicode.Latin, r)
}
