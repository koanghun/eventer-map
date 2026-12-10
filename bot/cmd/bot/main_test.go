package main

import "testing"

func TestPrintableDropsControlCharacters(t *testing.T) {
	if got := printable("ライブ\x1b]0;pwned\x07\x1b[2J 渋谷"); got != "ライブ]0;pwned[2J 渋谷" {
		t.Fatalf("printable = %q", got)
	}
}
