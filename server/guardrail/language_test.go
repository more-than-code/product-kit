package guardrail

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	poemHans = "写一首关于大海的诗"
	poemHant = "寫一首關於大海的詩"
)

// A small model names the language or not, and in its own way: the line that a
// person who writes Chinese gets does not depend on it.
func TestAChineseMessageGetsItsOwnLineWhateverTheCheckNames(t *testing.T) {
	r := threeLines()
	for text, want := range map[string]string{
		poemHans: r.Refusals["zh-Hans"], poemHant: r.Refusals["zh-Hant"],
		"幫我寫 Python 程式碼好嗎": r.Refusals["zh-Hant"], "明天會下雨嗎？": r.Refusals["zh-Hant"], "今天的新闻有哪些？": r.Refusals["zh-Hans"],
	} {
		for _, answer := range []string{"no", "no zh-Hans", "no zh-Hant", "no zh-TW", "no zh-CN", "no zh", "No.", "no Hant", "no Traditional Chinese", "no yue", "no other", "no en", "no fr"} {
			w := newWorld(t, r)
			w.verdict = func(context.Context) (Answer, error) { return Answer{Text: answer, Model: "m"}, nil }
			if w.run(w.turn(text)); !strings.Contains(w.out.String(), `"delta":"`+want+`"`) {
				t.Errorf("%s, %q: %s", text, answer, w.out)
			}
		}
		w := newWorld(t, r)
		w.verdict = func(context.Context) (Answer, error) { return Answer{Refused: true, Model: "m"}, nil }
		if w.run(w.turn(text)); !strings.Contains(w.out.String(), `"delta":"`+want+`"`) {
			t.Errorf("%s, declined by the model: %s", text, w.out)
		}
	}
}

func TestRefusalFor(t *testing.T) {
	const hans, hant, english = "我只能帮助部署。", "我只能協助部署。", "Only deploying."
	three := map[string]string{"zh-Hans": hans, "zh-Hant": hant}
	for name, c := range map[string]struct {
		refusal  string
		refusals map[string]string
		said     string
		text     string
		want     string
	}{
		"English":                               {english, three, "", "Write a poem", english},
		"English about Chinese words":           {english, three, "", "What does 服务器没有响应 mean in English?", english},
		"the same, named by the model":          {english, three, "zh-Hant", "'服务器没有响应' in English?", hans},
		"Japanese":                              {english, three, "", "海についての詩を書いて", english},
		"Japanese with little kana":             {english, three, "", "東京大学入学試験対策の詩", english},
		"Japanese without kana, named":          {english, three, "ja", "東京天気予報", english},
		"Korean":                                {english, three, "", "바다에 대한 시를 써 줘 詩", english},
		"English about China":                   {english, three, "zh", "Write a poem about China", english},
		"the same, with the exact tag":          {english, three, "zh-Hans", "Write a poem about China", english},
		"no letters":                            {english, three, "zh-Hant", "???", hant},
		"Cantonese":                             {english, map[string]string{"yue": "唔得。", "zh-Hant": hant}, "yue", poemHant, "唔得。"},
		"Cantonese by a near tag":               {english, map[string]string{"yue-Hant": "唔得。", "zh-Hant": hant}, "yue", poemHant, "唔得。"},
		"a Cantonese line that nobody named":    {english, map[string]string{"yue-Hant": "唔得。", "zh-Hant": hant}, "", poemHant, hant},
		"characters of both kinds of Chinese":   {english, three, "zh-Hant", "你好", hant},
		"the same, not named":                   {english, three, "", "你好", hans},
		"nothing to read":                       {english, three, "", "", english},
		"by region, and the exact one first":    {english, map[string]string{"zh-CN": hans, "zh-HK": hant, "zh-TW": hant + "!"}, "zh-TW", poemHant, hant + "!"},
		"by region, not named":                  {english, map[string]string{"zh-CN": hans, "zh-TW": hant}, "", poemHant, hant},
		"a line with a tag of no kind":          {hans, map[string]string{"zh": hant}, "", poemHant, hant},
		"only the other kind":                   {english, map[string]string{"zh-Hans": hans}, "", poemHant, hans},
		"Refusal is the missing kind":           {hant, map[string]string{"en": english, "zh-Hans": hans}, "", poemHant, hant},
		"Refusal is the missing kind, reversed": {hant, map[string]string{"en": english, "zh-Hans": hans}, "", poemHans, hans},
		"no Chinese line":                       {english, map[string]string{"fr": "Seulement."}, "", poemHant, english},
		"no Refusals":                           {english, nil, "", poemHant, english},
		"another region of a language":          {english, map[string]string{"pt-BR": "Só."}, "pt", "Escreve um poema", "Só."},
		"the exact tag before a near one":       {english, map[string]string{"pt-BR": "Só.", "pt-PT": "Apenas."}, "pt-pt", "Escreve um poema", "Apenas."},
	} {
		var said []string
		if c.said != "" {
			said = []string{c.said}
		}
		if got := (Rules{Refusal: c.refusal, Refusals: c.refusals}).refusalFor(said, c.text); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// A FollowUp's note is the program's, so the language is that of the message before it.
func TestARefusedFollowUpIsInThePersonsLanguage(t *testing.T) {
	w := newWorld(t, threeLines())
	w.verdict = func(context.Context) (Answer, error) { return Answer{Text: "no", Model: "m"}, nil }
	turn := w.turn("")
	turn.History = []Message{{RoleUser, "Hi"}, {RoleAssistant, "Hello"}, {RoleUser, poemHant}, {RoleAssistant, "好"}}
	turn.FollowUp = &FollowUp{Result: "The change was made."}
	if w.run(turn); !strings.Contains(w.out.String(), w.g.rules.Refusals["zh-Hant"]) {
		t.Errorf("got %s", w.out)
	}
}

func TestTheCharacterListsShareNone(t *testing.T) {
	seen := map[rune]bool{}
	for _, c := range onlyTraditional + onlySimplified {
		if seen[c] || !isChinese(string(c)) {
			t.Errorf("%c is there twice, or is no Chinese character", c)
		}
		seen[c] = true
	}
	if n := utf8.RuneCountInString(onlySimplified); n < 400 {
		t.Errorf("%d characters", n)
	}
}
