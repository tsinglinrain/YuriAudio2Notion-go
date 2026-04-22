package fanjiao

import (
	"regexp"
	"strconv"
	"strings"
)

type Description struct {
	Main         string
	Additional   string
	Tags         []string
	EpisodeCount int
}

// ParseDescription 解析原始描述文本。纯函数，入参出参，不持状态。
func ParseDescription(raw string) Description {
	main, additional := splitDescription(raw)
	return Description{
		Main:         main,
		Additional:   additional,
		Tags:         extractTags(additional),
		EpisodeCount: extractEpisodeCount(additional),
	}
}

// splitDescription 以"广播剧《"所在行的前一个换行为界切两段。
func splitDescription(raw string) (main, additional string) {
	before, _, ok := strings.Cut(raw, "广播剧《")
	if !ok {
		return raw, ""
	}
	split := strings.LastIndex(before, "\n")
	if split == -1 {
		return raw, ""
	}
	// 照搬 Python 的 -1（把 \n 前一个字符也吃掉）
	end := max(
		split-1, 0)
	return raw[:end], raw[split+1:]
}

var tagRe = regexp.MustCompile(`，([^，]+?)广播剧《`)

func extractTags(additional string) []string {
	m := tagRe.FindStringSubmatch(additional)
	if m == nil {
		return nil
	}
	s := strings.TrimSpace(m[1])
	s = strings.ReplaceAll(s, "百合", "")
	for _, t := range []string{"全一季", "全一期"} {
		s = strings.ReplaceAll(s, t, "")
	}
	if s == "" {
		return nil
	}
	// 中文字符是多字节，必须转成 rune 再切——string 切片是字节切片，会切坏 UTF-8。
	runes := []rune(s)
	const chunk = 2
	if len(runes)%chunk != 0 {
		return []string{s}
	}
	tags := make([]string, 0, len(runes)/chunk)
	for i := 0; i < len(runes); i += chunk {
		tags = append(tags, string(runes[i:i+chunk]))
	}
	return tags
}

var episodeRe = regexp.MustCompile(`正剧.*?(?:共\D*?)?(\d+|[一二两三四五六七八九十]+)[集期，]`)

var chineseNumerals = map[rune]int{
	'一': 1, '二': 2, '三': 3, '四': 4, '五': 5,
	'六': 6, '七': 7, '八': 8, '九': 9, '十': 10,
	'两': 2,
}

func extractEpisodeCount(additional string) int {
	m := episodeRe.FindStringSubmatch(additional)
	if m == nil {
		return 0
	}
	num := m[1]
	if n, err := strconv.Atoi(num); err == nil {
		return n
	}
	total, section := 0, 0
	for _, c := range num {
		v, ok := chineseNumerals[c]
		if !ok {
			return 0
		}
		if v == 10 {
			if section == 0 { // 独立的"十"等价于 1*10
				section = 1
			}
			total += section * 10
			section = 0
		} else {
			section = v
		}
	}
	return total + section
}
