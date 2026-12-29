package guardrail

import (
	"strings"
	"unicode"
)

// refusalFor picks the line for a "no" of the topic check, whose answer said the
// words after it. A small model does not always name the language, or names it
// another way ("zh-TW"), so what is certain is settled here, by the characters
// of text, what the person wrote last: whether it is Chinese, and which kind.
func (r Rules) refusalFor(said []string, text string) string {
	tag := ""
	if len(said) == 1 {
		tag = said[0]
	}
	lang := language(tag)
	named := r.named(tag)
	tagged := lang == "zh" || lang == "yue"
	switch {
	case tagged && !mayBeChinese(text): // "Write a poem about China" is not in Chinese.
		return r.Refusal
	case lang == "yue" && named != "":
		return named
	case tagged, isChinese(text) && lang != "ja" && lang != "ko":
		return r.chinese(tag, text)
	case named != "":
		return named
	}
	return r.Refusal
}

// named is the line with that tag, else the first one in its language, else "".
func (r Rules) named(tag string) (line string) {
	for _, t := range r.languages() {
		if strings.EqualFold(t, tag) {
			return r.Refusals[t]
		}
		if line == "" && language(tag) != "" && language(t) == language(tag) {
			line = r.Refusals[t]
		}
	}
	return line
}

// chinese picks among the Chinese lines, by the characters of text before the
// tag that the model gave. Without the right one another Chinese line is still
// better than one in another language.
func (r Rules) chinese(tag, text string) string {
	want := kindOfText(text)
	if want == "" {
		want = kindOfTag(tag)
	}
	any, match := "", ""
	for _, t := range r.languages() {
		if language(t) != "zh" {
			continue
		}
		have := kindOfTag(t)
		if have == "" {
			have = kindOfText(r.Refusals[t])
		}
		if want != "" && have == want && (match == "" || strings.EqualFold(t, tag)) {
			match = r.Refusals[t]
		}
		if any == "" {
			any = r.Refusals[t]
		}
	}
	if match != "" {
		return match
	}
	if any == "" || isChinese(r.Refusal) {
		return r.Refusal
	}
	return any
}

// language is the tag's language in lower case, or "" for what is no tag.
func language(tag string) string {
	if !langShape.MatchString(tag) {
		return ""
	}
	lang, _, _ := strings.Cut(strings.ToLower(tag), "-")
	return lang
}

// The two ways to write Chinese, as a language tag has them.
const (
	simplified  = "hans"
	traditional = "hant"
)

// kindOfTag is the kind of Chinese that a tag names, by its script or its region.
func kindOfTag(tag string) string {
	for _, part := range strings.Split(strings.ToLower(tag), "-") {
		switch part {
		case simplified, "cn", "sg", "my":
			return simplified
		case traditional, "tw", "hk", "mo":
			return traditional
		}
	}
	return ""
}

// isChinese says whether text is Chinese, by its characters. It is careful: a
// sentence in another language with a few Chinese words in it is not, nor is
// anything with Japanese or Korean letters.
func isChinese(text string) bool {
	chars, words, inWord := 0, 0, false
	for _, c := range text {
		switch {
		case unicode.In(c, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			return false
		case unicode.Is(unicode.Han, c):
			chars++
			inWord = false
		case unicode.IsLetter(c):
			if !inWord {
				words++
			}
			inWord = true
		default:
			inWord = false
		}
	}
	return chars > 3*words
}

// mayBeChinese is false for text that has letters and no Chinese character.
func mayBeChinese(text string) bool {
	han := func(c rune) bool { return unicode.Is(unicode.Han, c) }
	return strings.ContainsFunc(text, han) || !strings.ContainsFunc(text, unicode.IsLetter)
}

// kindOfText is the kind of Chinese that text is written in, by the characters
// that only one of them has, or "" when it holds none or as many of each.
func kindOfText(text string) string {
	n := 0
	for _, c := range text {
		if strings.ContainsRune(onlyTraditional, c) {
			n++
		} else if strings.ContainsRune(onlySimplified, c) {
			n--
		}
	}
	switch {
	case n > 0:
		return traditional
	case n < 0:
		return simplified
	}
	return ""
}

// Common characters that are written differently, without those that both kinds use.
const (
	onlyTraditional = "這個們來時說為會對過還沒開關與請問寫詩學國發動經濟現實點題應該麼樣從長門見觀聽讀話語詞誰讓給買賣錢車東馬鳥魚風飛電腦網頁" +
		"號碼檔資訊設備務員區業產場機構統計圖畫書張條類歲齡歡樂愛戀親媽體醫藥療熱氣溫涼霧陽陰陣雙單獨雜難離顏頭顯響項順須預領頻顧" +
		"館飯飲養驗驚麗麥黃齊齒龍龜記訂訓討許論證評詢試詳認誤誠調談謝識譯議護變貓貝負財責貨貴費賽贊贏趕趙跡軍軟載輕輛輸轉辦農邊遠" +
		"運進連達遲選遺郵鄉醬釋針鐘鋼錄錯鍵鎖鏡鐵閉間閱隊階際陸險隨隱雖靜韓額壓壞壘壯壽夢夾奪奮孫寧寶審層屬島嶼幣幫庫廳彈強歸當彎" +
		"復徑恆惡惱悶態慣慮憂憶懷戰戲擇擊擔擠擴攝攜攤敗敘敵數斷無舊晉曉暫術楊槍樓標樹橋檢權歐殘殺殼毀決況淚淨淺漢滅滿漁漸潔潛澤濕" +
		"灣煙煩燈燒營爭爺牆狀獎獲環瑪瓊畢畝盡監盤眾禮禪禿稱積穩窮竊競筆節簡簽籃糧級紀約紅納純紙紛終組結絕絲綠維緊線練縣縮總績織繞" +
		"繪繼續罰罷羅聖聞聯聲職肅脅腳脫膽臉臨舉艦艱莊華藍藝蘇蘭虛補裝規視覺覽訪創劇劍劉則剛勞勢勵勸匯協卻廁厭參吳喚嗎嘗嘆團圍園圓" +
		"執報塊墳夠奧婦嬰宮寬尋導將專尷岡峽崗嚴於後裡幾種週製複隻鬆遊"
	onlySimplified = "这个们来时说为会对过还没开关与请问写诗学国发动经济现实点题应该么样从长门见观听读话语词谁让给买卖钱车东马鸟鱼风飞电脑网页" +
		"号码档资讯设备务员区业产场机构统计图画书张条类岁龄欢乐爱恋亲妈体医药疗热气温凉雾阳阴阵双单独杂难离颜头显响项顺须预领频顾" +
		"馆饭饮养验惊丽麦黄齐齿龙龟记订训讨许论证评询试详认误诚调谈谢识译议护变猫贝负财责货贵费赛赞赢赶赵迹军软载轻辆输转办农边远" +
		"运进连达迟选遗邮乡酱释针钟钢录错键锁镜铁闭间阅队阶际陆险随隐虽静韩额压坏垒壮寿梦夹夺奋孙宁宝审层属岛屿币帮库厅弹强归当弯" +
		"复径恒恶恼闷态惯虑忧忆怀战戏择击担挤扩摄携摊败叙敌数断无旧晋晓暂术杨枪楼标树桥检权欧残杀壳毁决况泪净浅汉灭满渔渐洁潜泽湿" +
		"湾烟烦灯烧营争爷墙状奖获环玛琼毕亩尽监盘众礼禅秃称积稳穷窃竞笔节简签篮粮级纪约红纳纯纸纷终组结绝丝绿维紧线练县缩总绩织绕" +
		"绘继续罚罢罗圣闻联声职肃胁脚脱胆脸临举舰艰庄华蓝艺苏兰虚补装规视觉览访创剧剑刘则刚劳势励劝汇协却厕厌参吴唤吗尝叹团围园圆" +
		"执报块坟够奥妇婴宫宽寻导将专尴冈峡岗严"
)
