package check

import (
	"strings"
	"testing"

	"eventer-map-bot/internal/lang"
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

func TestReply(t *testing.T) {
	const names = "ミルキーステップ 冬の定期公演\n뉴진스 최고"
	cases := []struct {
		name string
		l    lang.Lang
		in   string
		ok   bool
	}{
		{"korean", lang.Korean, "첫 맨 앞자리 완전 축하해~! 마음껏 즐기고 와✨", true},
		{"korean quoting the event", lang.Korean, "ミルキーステップ 공연 진짜 기대된다! 나도 완전 궁금해~", true},
		{"korean with leaked japanese", lang.Korean, "진짜 エモい 공연이 될 것 같아! 완전 기대돼~", false},
		{"japanese for korean", lang.Korean, "初最前おめでと〜！ガチ一生の思い出じゃん✨", false},
		{"english for korean", lang.Korean, "Congrats on your first front row!", false},
		{"korean link", lang.Korean, "자세한 건 https://example.com 여기서 확인해봐!", false},
		{"korean mention", lang.Korean, "@alice 같이 가자고 해봐~ 완전 재밌겠다!", false},
		{"english", lang.English, "Omg congrats on your first front row!!", true},
		{"english quoting the event", lang.English, "I'm so curious about ミルキーステップ too!", true},
		{"english with leaked japanese", lang.English, "That is so エモい, have the best time!", false},
		{"chinese", lang.Chinese, "第一次最前排，太恭喜啦！当天一定要玩得开心哦！", true},
		{"chinese with leaked japanese", lang.Chinese, "第一次最前排，太恭喜啦！マジ玩得开心哦！", false},
		{"cyrillic", lang.Korean, "공연 진짜 기대된다! привет 완전 궁금해~", false},
		{"japanese stays strict", lang.Japanese, "뉴진스のライブ楽しみだね〜！", false},
	}
	for _, c := range cases {
		if err := Reply(c.in, 100, c.l, names); (err == nil) != c.ok {
			t.Errorf("%s: got err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}
