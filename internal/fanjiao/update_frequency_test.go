package fanjiao

import (
	"reflect"
	"testing"
)

func TestFormatUpdateFrequency(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"空串 → 未知", "", []string{"未知"}},
		{"含完结 → 已完结", "完结", []string{"已完结"}},
		{"含完结(其他文本) → 已完结", "本剧已完结", []string{"已完结"}},
		{"单个周几", "每周四", []string{"每周四更新"}},
		{"多个周几", "每周一、周四更新", []string{"每周一更新", "每周四更新"}},
		{"周日", "每周日", []string{"每周日更新"}},
		{"无周几关键词 → 原样", "周更", []string{"周更"}},
		{"其他原样", "不定期", []string{"不定期"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatUpdateFrequency(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FormatUpdateFrequency(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}
