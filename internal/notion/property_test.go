package notion

import (
	"reflect"
	"testing"
	"time"
)

// property.go 里的构造器都是纯函数: 输入 → 一个 map[string]any.
// 因此测试逻辑就是"构造 → 断言 deep-equal 期望 shape", 没有 setup / teardown.

func TestTitle(t *testing.T) {
	got := Title("某某广播剧")
	want := H{
		"title": []H{
			{"text": H{"content": "某某广播剧"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}

func TestRichText(t *testing.T) {
	got := RichText("简介内容")
	want := H{
		"rich_text": []H{
			{"text": H{"content": "简介内容"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}

func TestNumber(t *testing.T) {
	got := Number(12345.6)
	want := H{"number": 12345.6}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}

// Select 有两条分支: 非空 → object; 空 → nil (清空字段).
// 表驱动一次盖全.
func TestSelect(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want H
	}{
		{"非空", "现代", H{"select": H{"name": "现代"}}},
		{"空字符串 → null (清空)", "", H{"select": nil}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Select(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Select(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

func TestMultiSelect(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want H
	}{
		{
			name: "多个 tag 按顺序",
			in:   []string{"现代", "都市"},
			want: H{"multi_select": []H{
				{"name": "现代"},
				{"name": "都市"},
			}},
		},
		{
			name: "空 slice → 空数组 (清空字段)",
			in:   []string{},
			want: H{"multi_select": []H{}},
		},
		{
			name: "nil slice 也是空数组 (Go 里 len(nil slice)==0)",
			in:   nil,
			want: H{"multi_select": []H{}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MultiSelect(tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MultiSelect(%#v) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

func TestURL(t *testing.T) {
	got := URL("https://example.com")
	want := H{"url": "https://example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}

func TestDate(t *testing.T) {
	d := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	got := Date(d)
	want := H{"date": H{"start": d}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}

func TestUploadedFile(t *testing.T) {
	got := UploadedFile("封面.png", "abc-123")
	want := H{
		"files": []H{
			{
				"name":        "封面.png",
				"type":        "file_upload",
				"file_upload": H{"id": "abc-123"},
			},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got = %#v, want %#v", got, want)
	}
}
