package fanjiao

import (
	"reflect"
	"testing"
)

func TestParseDescription(t *testing.T) {
	// 表驱动：一个 struct 切片装所有用例，循环跑。
	// 新增用例只加一条 {}，不改循环体——Go 社区最常见的测试组织方式。
	tests := []struct {
		name string
		raw  string
		want Description
	}{
		{
			name: "完整：主描述 + 标签 + 集数",
			raw:  "这是简介 \n某某工作室制作，百合现代都市广播剧《神龛》全一季，正剧共12集，番外2集。",
			want: Description{
				Main:         "这是简介",
				Additional:   "某某工作室制作，百合现代都市广播剧《神龛》全一季，正剧共12集，番外2集。",
				Tags:         []string{"现代", "都市"},
				EpisodeCount: 12,
			},
		},
		{
			name: "中文数字集数（十二）",
			raw:  "剧情梗概 \n某社制作，百合广播剧《XX》，正剧共十二集，",
			want: Description{
				Main:         "剧情梗概",
				Additional:   "某社制作，百合广播剧《XX》，正剧共十二集，",
				Tags:         nil, // 标签仅 "百合"，替换后为空
				EpisodeCount: 12,  // 十 + 二
			},
		},
		{
			name: "找不到\"广播剧《\"——整段进 Main",
			raw:  "只是个简介，没有分界标记",
			want: Description{
				Main:         "只是个简介，没有分界标记",
				Additional:   "",
				Tags:         nil,
				EpisodeCount: 0,
			},
		},
		{
			name: "有\"广播剧《\"但前面没换行——也当没分界",
			raw:  "某社制作，百合广播剧《XX》，正剧共3集。",
			want: Description{
				Main:         "某社制作，百合广播剧《XX》，正剧共3集。",
				Additional:   "",
				Tags:         nil,
				EpisodeCount: 0,
			},
		},
		{
			name: "空字符串",
			raw:  "",
			want: Description{},
		},
	}

	for _, tc := range tests {
		// t.Run 起子测试，失败时日志带名字，也可以 -run 精确定位
		t.Run(tc.name, func(t *testing.T) {
			got := ParseDescription(tc.raw)

			// 基础类型用 != 比较
			if got.Main != tc.want.Main {
				t.Errorf("Main = %q, want %q", got.Main, tc.want.Main)
			}
			if got.Additional != tc.want.Additional {
				t.Errorf("Additional = %q, want %q", got.Additional, tc.want.Additional)
			}
			if got.EpisodeCount != tc.want.EpisodeCount {
				t.Errorf("EpisodeCount = %d, want %d", got.EpisodeCount, tc.want.EpisodeCount)
			}
			// slice 不能用 ==，用 reflect.DeepEqual
			if !reflect.DeepEqual(got.Tags, tc.want.Tags) {
				t.Errorf("Tags = %#v, want %#v", got.Tags, tc.want.Tags)
			}
		})
	}
}

// 单独测一下中文数字映射，展示"只测一个小函数"的写法
func TestExtractEpisodeCount(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"正剧共5集", 5},
		{"正剧共五集，", 5},
		{"正剧共十集", 10},
		{"正剧共十二集", 12}, // 10 + 2
		{"正剧共两期", 2},
		{"正剧共八期", 8},
		{"没有集数字样", 0},
		{"正剧共三十五集", 35}, // 当前算法 3+10+5=18 ≠ 35，写测试暴露这个局限
		{"正剧共二十集", 20},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got := extractEpisodeCount(tc.in)
			if got != tc.want {
				t.Errorf("extractEpisodeCount(%q) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}
