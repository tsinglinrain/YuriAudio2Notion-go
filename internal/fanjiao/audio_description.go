package fanjiao

import (
	"regexp"
	"slices"
	"strings"
)

// AudioDescription 是从 Audio.Description 解析出的制作组信息 + 歌词。
// 与 Description（专辑描述）并列：一个解析专辑层级数据，一个解析单集音频。
type AudioDescription struct {
	Singer   []string // 演唱
	Lyricist []string // 作词
	Composer []string // 作曲
	Arranger []string // 编曲
	Mixer    []string // 混音
	Lyrics   string   // 歌词正文（如果有）
}

// 歌词分界正则——四种模式按优先级，文本里最早匹配上的那个作为分界点。
//
// 包级 `var` 而非 `const`：MustCompile 是函数调用，只能用 var；init 时编译一次复用。
var lyricsBoundaryRes = []*regexp.Regexp{
	regexp.MustCompile(`——《[^》]*》歌词——`), // ——《歌名》歌词——
	regexp.MustCompile(`【歌词】`),              // 【歌词】
	regexp.MustCompile(`(?m)^歌词\s*[：:]`),    // 行首 "歌词：" / "歌词:"，(?m) 启用 multiline
	regexp.MustCompile(`\n—{3,}\n`),           // \n———\n 长破折号分隔线
}

// 一行 "职责：姓名" / "职责:姓名" 的格式。冒号中英文都接受。
var creditLineRe = regexp.MustCompile(`^([^：:]+)[：:](.+)$`)

// 职责内的子职责分隔（"作曲/演唱：xxx"）
var roleSepRe = regexp.MustCompile(`[/／]`)

// 姓名内的多人分隔（顿号、全角逗号、半角逗号）
var nameSepRe = regexp.MustCompile(`[、，,]`)

// 微博 / B 站等平台 handle："@xxxx" 一直到下一个分隔符
var handleRe = regexp.MustCompile(`@[^\s、，,]+`)

// ParseAudioDescription 解析单集音频的描述文本，提取演唱/作词/作曲/编曲/混音 + 歌词。
// 与 ParseDescription（专辑描述）并列；同包不能重名，所以加 Audio 前缀。
func ParseAudioDescription(raw string) AudioDescription {
	credits, lyrics := splitCreditsAndLyrics(raw)
	return parseCredits(credits, lyrics)
}

// splitCreditsAndLyrics 把描述切成"制作信息"+"歌词"两段。
// 没找到任何分界标记时，整段进 credits，lyrics 为空——这样歌曲（有歌词）和广播剧
// 单集（无歌词）能用同一个函数。
func splitCreditsAndLyrics(raw string) (credits, lyrics string) {
	earliestStart, earliestEnd := -1, -1
	for _, re := range lyricsBoundaryRes {
		loc := re.FindStringIndex(raw)
		if loc == nil {
			continue
		}
		if earliestStart == -1 || loc[0] < earliestStart {
			earliestStart, earliestEnd = loc[0], loc[1]
		}
	}
	if earliestStart == -1 {
		return raw, ""
	}
	return raw[:earliestStart], strings.TrimLeft(raw[earliestEnd:], "\n")
}

// parseCredits 逐行解析制作信息文本，按 "职责：姓名" 格式提取。
// 同一姓名重复出现只追加一次（保留首次出现顺序）。
func parseCredits(creditsText, lyrics string) AudioDescription {
	out := AudioDescription{Lyrics: lyrics}

	// addUnique 把 names 里没在 *target 中出现过的追加进去。
	// 用 *[]string 因为要修改 out 字段的切片本体——append 可能扩容换底层数组。
	addUnique := func(target *[]string, names []string) {
		for _, n := range names {
			if !slices.Contains(*target, n) {
				*target = append(*target, n)
			}
		}
	}

	// apply 根据职责字符串把 names 加进对应字段。
	// 直接 switch——比 map[string]*[]string 那种间接寻址直观、零开销。
	apply := func(role string, names []string) {
		switch role {
		case "演唱":
			addUnique(&out.Singer, names)
		case "作词":
			addUnique(&out.Lyricist, names)
		case "作曲":
			addUnique(&out.Composer, names)
		case "编曲":
			addUnique(&out.Arranger, names)
		case "混音", "分轨混音": // 一个 case 多值——"分轨混音" 是 "混音" 的别名
			addUnique(&out.Mixer, names)
		case "作编曲": // 一个职责落到两个字段
			addUnique(&out.Composer, names)
			addUnique(&out.Arranger, names)
		}
	}

	// strings.SplitSeq 是 Go 1.24+ 的迭代器版——惰性产出每一行，
	// 不预先分配整个 []string，比 strings.Split 省内存。
	for line := range strings.SplitSeq(creditsText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := creditLineRe.FindStringSubmatch(line)
		if m == nil {
			continue // 不是 "职责：姓名" 格式的行（小标题、空行等）就跳过
		}
		rolesStr := strings.TrimSpace(m[1])
		namesStr := strings.TrimSpace(m[2])

		names := parseNames(namesStr)
		if len(names) == 0 {
			continue
		}
		for _, role := range roleSepRe.Split(rolesStr, -1) {
			apply(strings.TrimSpace(role), names)
		}
	}
	return out
}

// parseNames 切分姓名字符串：先剥 @handle，再按 、/ ，/ , 拆多人。
//
// 例：
//
//	"ZIMA芝麻酱@ZIMA芝麻酱、徐安@徐安-Valeri" → ["ZIMA芝麻酱", "徐安"]
func parseNames(s string) []string {
	cleaned := handleRe.ReplaceAllString(s, "")
	parts := nameSepRe.Split(cleaned, -1)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
