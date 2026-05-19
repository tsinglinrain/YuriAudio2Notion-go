package fanjiao

import (
	"regexp"
	"strings"
)

var weekdayRe = regexp.MustCompile(`周([一二三四五六日])`)

// FormatUpdateFrequency 把 Fanjiao 的 update_frequency 原文格式化成 Notion MultiSelect 列表。
//
// 规则:
//
//	""               → ["未知"]
//	含"完结"          → ["已完结"]
//	含"周X"(一..日)   → ["每周X更新", ...] 每个周几一个 tag
//	其他             → [原文]
func FormatUpdateFrequency(s string) []string {
	if s == "" {
		return []string{"未知"}
	}
	if strings.Contains(s, "完结") {
		return []string{"已完结"}
	}
	matches := weekdayRe.FindAllStringSubmatch(s, -1)
	if len(matches) > 0 {
		out := make([]string, len(matches))
		for i, m := range matches {
			out[i] = "每周" + m[1] + "更新"
		}
		return out
	}
	return []string{s}
}
