package fanjiao

import (
	"reflect"
	"testing"
)

// 表驱动测一组对外 ParseAudioDescription 的常见输入. 风格与 description_test.go 一致.
func TestParseAudioDescription(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want AudioDescription
	}{
		{
			name: "完整: 多职责 + @handle + 歌词分界(——《》——)",
			raw: `演唱：徐安@徐安-Valeri、ZIMA芝麻酱@ZIMA芝麻酱
作词：某人
作曲/编曲：另一人
混音：第三人

——《某曲》歌词——
第一句
第二句`,
			want: AudioDescription{
				Singer:   []string{"徐安", "ZIMA芝麻酱"},
				Lyricist: []string{"某人"},
				Composer: []string{"另一人"},
				Arranger: []string{"另一人"},
				Mixer:    []string{"第三人"},
				Lyrics:   "第一句\n第二句",
			},
		},
		{
			name: "别名: 分轨混音 → Mixer",
			raw:  "分轨混音：A",
			want: AudioDescription{Mixer: []string{"A"}},
		},
		{
			name: "别名: 作编曲 → 同时进 Composer + Arranger",
			raw:  "作编曲：B",
			want: AudioDescription{
				Composer: []string{"B"},
				Arranger: []string{"B"},
			},
		},
		{
			name: "去重: 同一姓名多次只追加一次",
			raw:  "演唱：甲、乙、甲",
			want: AudioDescription{Singer: []string{"甲", "乙"}},
		},
		{
			name: "歌词分界: 【歌词】",
			raw: `演唱：A
【歌词】
歌词第一行`,
			want: AudioDescription{
				Singer: []string{"A"},
				Lyrics: "歌词第一行",
			},
		},
		{
			name: "歌词分界: 行首'歌词:' (multiline)",
			raw: `演唱：A
歌词:
词正文`,
			want: AudioDescription{
				Singer: []string{"A"},
				Lyrics: "词正文",
			},
		},
		{
			name: "歌词分界: ———长破折号",
			raw:  "演唱：A\n\n———\n词内容",
			want: AudioDescription{
				Singer: []string{"A"},
				Lyrics: "词内容",
			},
		},
		{
			name: "无歌词分界: 整段进 credits, Lyrics 空",
			raw:  "演唱：A",
			want: AudioDescription{Singer: []string{"A"}},
		},
		{
			name: "无效行(无冒号) 跳过, 不报错",
			raw: `这一行没有冒号
演唱：B`,
			want: AudioDescription{Singer: []string{"B"}},
		},
		{
			name: "空姓名行跳过",
			raw:  "演唱：",
			want: AudioDescription{},
		},
		{
			name: "空字符串",
			raw:  "",
			want: AudioDescription{},
		},
		{
			name: "多人姓名混合分隔: 顿号 + 半角逗号 + 全角逗号",
			raw:  "作词：甲、乙,丙，丁",
			want: AudioDescription{Lyricist: []string{"甲", "乙", "丙", "丁"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseAudioDescription(tc.raw)

			// 6 个字段一一比较. slice 必须 reflect.DeepEqual; string 用 != 即可.
			if !reflect.DeepEqual(got.Singer, tc.want.Singer) {
				t.Errorf("Singer = %#v, want %#v", got.Singer, tc.want.Singer)
			}
			if !reflect.DeepEqual(got.Lyricist, tc.want.Lyricist) {
				t.Errorf("Lyricist = %#v, want %#v", got.Lyricist, tc.want.Lyricist)
			}
			if !reflect.DeepEqual(got.Composer, tc.want.Composer) {
				t.Errorf("Composer = %#v, want %#v", got.Composer, tc.want.Composer)
			}
			if !reflect.DeepEqual(got.Arranger, tc.want.Arranger) {
				t.Errorf("Arranger = %#v, want %#v", got.Arranger, tc.want.Arranger)
			}
			if !reflect.DeepEqual(got.Mixer, tc.want.Mixer) {
				t.Errorf("Mixer = %#v, want %#v", got.Mixer, tc.want.Mixer)
			}
			if got.Lyrics != tc.want.Lyrics {
				t.Errorf("Lyrics = %q, want %q", got.Lyrics, tc.want.Lyrics)
			}
		})
	}
}

// 单独测 parseNames——展示"unexported 函数也能在同包 _test.go 里直接调"
// (test file 属于同包, 不走 import, 私有标识符可见).
func TestParseNames(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"单人", "甲", []string{"甲"}},
		{"顿号分隔", "甲、乙", []string{"甲", "乙"}},
		{"混合分隔符", "甲，乙,丙", []string{"甲", "乙", "丙"}},
		{"@handle 剥掉", "甲@handle、乙@another", []string{"甲", "乙"}},
		{"两侧空白 trim", "  甲  、  乙  ", []string{"甲", "乙"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseNames(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseNames(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

// 单独测 splitCreditsAndLyrics 的"取最早匹配的分界"行为.
// 当多个分界 marker 同时出现, 应该取**位置最靠前**的那个作为切点.
func TestSplitCreditsAndLyrics_EarliestWins(t *testing.T) {
	raw := "演唱：A\n【歌词】\n中间\n——《X》歌词——\n后段"
	// 【歌词】 出现在 ——《X》歌词—— 前面, 应该按 【歌词】 切.
	credits, lyrics := splitCreditsAndLyrics(raw)
	wantCredits := "演唱：A\n"
	wantLyrics := "中间\n——《X》歌词——\n后段"
	if credits != wantCredits {
		t.Errorf("credits = %q, want %q", credits, wantCredits)
	}
	if lyrics != wantLyrics {
		t.Errorf("lyrics = %q, want %q", lyrics, wantLyrics)
	}
}
