package lang

import "testing"

func TestDetect(t *testing.T) {
	cases := map[string]Lang{
		"ありがとう！当日たのしみ〜":         Japanese,
		"現地参戦確定":                Japanese,
		"推し最高":                  Japanese,
		"終了時間未定":                Japanese,
		"SHIBUYA DESEO LIVE 最高": Japanese,
		"THE ALFEE 最高":          Japanese,
		"뉴진스のライブ行きたい":           Japanese,
		"LIVE!!":                Japanese,
		"🔥🔥":                    Japanese,
		"":                      Japanese,
		"이베마쨩 안녕! 이번 공연 기대된다": Korean,
		"ㅋㅋㅋㅋ":                               Korean,
		"@イベマちゃん 안녕":                         Korean,
		"ミルキーステップ 가고싶어":                      Korean,
		"夜明けのシグナル 보러 갈 거야":                   Korean,
		"@イベマちゃん are you going?":             English,
		"Thank you!":                         English,
		"I love ミルキーステップ so much":            English,
		"so excited for 夜明 live, hope to go": English,
		"我也想去":                               Chinese,
		"你好！":                                Chinese,
		"这场演出太棒了":                            Chinese,
		"ミルキーステップ 的演出好想去":                    Chinese,
	}
	for in, want := range cases {
		if got := Detect(in); got != want {
			t.Errorf("Detect(%q) = %s, want %s", in, got, want)
		}
	}
}
