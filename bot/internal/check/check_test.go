package check

import (
	"strings"
	"testing"
)

func TestJapanesePost(t *testing.T) {
	cases := []struct {
		name string
		in   string
		ok   bool
	}{
		{"clean", "夜明けのシグナルのワンマン、ガチでアガるじゃん！ウチも気になる〜🔥", true},
		{"simplified chinese", "スマホの充電は满充電にしておくと安心だよ〜ほんとに", false},
		{"hangul", "興味ある人は気軽に연락してね！待ってるよ〜", false},
		{"vietnamese", "ライブの楽しみ方はmình次第だよ〜みんな！", false},
		{"cyrillic", "ライブ最高じゃん！привет みんな〜", false},
		{"url", "詳細はこちら https://example.com だよ〜みんな見てね！", false},
		{"bare domain", "詳細はwww.example.comにあるよ〜みんな見てね！", false},
		{"mention", "@someone ライブ一緒に行こうよ〜楽しみ！", false},
		{"fullwidth mention", "＠someone ライブ一緒に行こうよ〜楽しみ！", false},
		{"band name in ascii is fine", "SHIBUYA DESEOでネコプラpixx.のライブとかアガるじゃん！", true},
		{"too short", "いいね", false},
		{"too long", strings.Repeat("あ", 141), false},
		{"no kana", "这是中文帖子没有假名的内容测试一下", false},
	}
	for _, c := range cases {
		err := JapanesePost(c.in, 140)
		if (err == nil) != c.ok {
			t.Errorf("%s: got err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}
