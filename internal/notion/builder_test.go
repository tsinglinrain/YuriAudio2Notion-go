package notion

import (
	"testing"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

// ── BuildAlbumProperties ───────────────────────────────────────────────────

func TestBuildAlbumProperties_AllFields(t *testing.T) {
	pkg := &fanjiao.AlbumPackage{
		Album: &fanjiao.Album{
			Name:        "测试专辑",
			AuthorName:  "作者A",
			UpName:      "主播A",
			Play:        1000,
			Liked:       200,
			Price:       0,
			PublishDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		},
		CVs: []fanjiao.CV{
			{Name: "主役A", RoleName: "角色A", CVType: 1},
			{Name: "协役B", RoleName: "角色B", CVType: 2},
		},
		Description: fanjiao.Description{
			Main:         "主简介",
			Additional:   "附加信息",
			Tags:         []string{"都市", "甜"},
			EpisodeCount: 12,
		},
		UpdateFrequency: []string{"每周一更新"},
		Source:          "原创",
		Commercial:      "非商",
		AlbumLink:       "https://s.rela.me/c/1SqTNu?album_id=42",
	}
	covers := AlbumCoverIDs{
		Cover:      "cover-id",
		Horizontal: "horiz-id",
		Square:     "square-id",
	}

	props := BuildAlbumProperties(pkg, covers)

	// 验证关键字段存在且类型正确
	checks := []struct {
		field string
		check func(any) bool
		desc  string
	}{
		{string(notionfields.AlbumName), isTitle("测试专辑"), "Title(测试专辑)"},
		{string(notionfields.AlbumDescriptionMain), isRichText("主简介"), "RichText(主简介)"},
		{string(notionfields.AlbumDescriptionAdditional), isRichText("附加信息"), "RichText(附加信息)"},
		{string(notionfields.AlbumPlay), isNumber(1000), "Number(1000)"},
		{string(notionfields.AlbumLiked), isNumber(200), "Number(200)"},
		{string(notionfields.AlbumPrice), isNumber(0), "Number(0)"},
		{string(notionfields.AlbumEpisodeCount), isNumber(12), "Number(12)"},
		{string(notionfields.AlbumAuthor), isSelect("作者A"), "Select(作者A)"},
		{string(notionfields.AlbumUpName), isSelect("主播A"), "Select(主播A)"},
		{string(notionfields.AlbumSource), isSelect("原创"), "Select(原创)"},
		{string(notionfields.AlbumCommercial), isSelect("非商"), "Select(非商)"},
		{string(notionfields.AlbumMainCV), isMultiSelectContaining("主役A"), "MultiSelect 含 主役A"},
		{string(notionfields.AlbumSupportingCV), isMultiSelectContaining("协役B"), "MultiSelect 含 协役B"},
		{string(notionfields.AlbumMainCVRole), isMultiSelectContaining("角色A"), "MultiSelect 含 角色A"},
		{string(notionfields.AlbumSupportingCVRole), isMultiSelectContaining("角色B"), "MultiSelect 含 角色B"},
		{string(notionfields.AlbumTags), isMultiSelectContaining("都市"), "MultiSelect 含 都市"},
		{string(notionfields.AlbumUpdateFreq), isMultiSelectContaining("每周一更新"), "MultiSelect 含 每周一更新"},
		{string(notionfields.AlbumPlatform), isMultiSelectContaining("饭角"), "MultiSelect 含 饭角"},
		{string(notionfields.AlbumLink), isURL("https://s.rela.me/c/1SqTNu?album_id=42"), "URL(album link)"},
		{string(notionfields.AlbumCover), isFile("cover-id"), "File(cover-id)"},
		{string(notionfields.AlbumCoverHorizontal), isFile("horiz-id"), "File(horiz-id)"},
		{string(notionfields.AlbumCoverSquare), isFile("square-id"), "File(square-id)"},
	}

	for _, c := range checks {
		v, ok := props[c.field]
		if !ok {
			t.Errorf("missing field %q (want %s)", c.field, c.desc)
			continue
		}
		if !c.check(v) {
			t.Errorf("field %q: got %#v, want %s", c.field, v, c.desc)
		}
	}
}

func TestBuildAlbumProperties_EmptyCovers(t *testing.T) {
	pkg := &fanjiao.AlbumPackage{
		Album: &fanjiao.Album{Name: "空封面专辑"},
		Description: fanjiao.Description{
			Tags: []string{},
		},
		UpdateFrequency: []string{"未知"},
		Source:          "原创",
		Commercial:      "非商",
	}

	props := BuildAlbumProperties(pkg, AlbumCoverIDs{})

	for _, field := range []string{
		string(notionfields.AlbumCover),
		string(notionfields.AlbumCoverHorizontal),
		string(notionfields.AlbumCoverSquare),
	} {
		if _, ok := props[field]; ok {
			t.Errorf("field %q should be absent when cover ID is empty", field)
		}
	}
}

// ── BuildAudioProperties ───────────────────────────────────────────────────

func TestBuildAudioProperties_AllFields(t *testing.T) {
	pkg := &fanjiao.AudioPackage{
		Audio: &fanjiao.Audio{
			Name:        "第一集",
			Play:        500,
			PublishDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Description: "原始描述",
		},
		Description: fanjiao.AudioDescription{
			Singer:   []string{"歌手A"},
			Lyricist: []string{"词人B"},
			Composer: []string{"曲人C"},
			Arranger: []string{"编曲D"},
			Mixer:    []string{"混音E"},
			Lyrics:   "歌词正文",
		},
	}

	props := BuildAudioProperties(pkg, "audio-cover-id")

	checks := []struct {
		field string
		check func(any) bool
		desc  string
	}{
		{string(notionfields.AudioName), isTitle("第一集"), "Title(第一集)"},
		{string(notionfields.AudioPlay), isNumber(500), "Number(500)"},
		{string(notionfields.AudioDescription), isRichText("原始描述"), "RichText(原始描述)"},
		{string(notionfields.AudioSinger), isMultiSelectContaining("歌手A"), "MultiSelect 含 歌手A"},
		{string(notionfields.AudioLyricist), isMultiSelectContaining("词人B"), "MultiSelect 含 词人B"},
		{string(notionfields.AudioComposer), isMultiSelectContaining("曲人C"), "MultiSelect 含 曲人C"},
		{string(notionfields.AudioArranger), isMultiSelectContaining("编曲D"), "MultiSelect 含 编曲D"},
		{string(notionfields.AudioMixer), isMultiSelectContaining("混音E"), "MultiSelect 含 混音E"},
		{string(notionfields.AudioLyrics), isRichText("歌词正文"), "RichText(歌词正文)"},
		{string(notionfields.AudioPlatform), isMultiSelectContaining("饭角"), "MultiSelect 含 饭角"},
		{string(notionfields.AudioCover), isFile("audio-cover-id"), "File(audio-cover-id)"},
	}

	for _, c := range checks {
		v, ok := props[c.field]
		if !ok {
			t.Errorf("missing field %q (want %s)", c.field, c.desc)
			continue
		}
		if !c.check(v) {
			t.Errorf("field %q: got %#v, want %s", c.field, v, c.desc)
		}
	}
}

func TestBuildAudioProperties_EmptyCover(t *testing.T) {
	pkg := &fanjiao.AudioPackage{
		Audio:       &fanjiao.Audio{Name: "无封面"},
		Description: fanjiao.AudioDescription{},
	}

	props := BuildAudioProperties(pkg, "")

	if _, ok := props[string(notionfields.AudioCover)]; ok {
		t.Error("Cover field should be absent when coverID is empty")
	}
}

// ── Subset ─────────────────────────────────────────────────────────────────

func TestSubset(t *testing.T) {
	all := Properties{
		"Name": Title("x"),
		"播放":   Number(100),
		"Tags": MultiSelect([]string{"a"}),
	}

	tests := []struct {
		name      string
		names     []string
		wantCount int
		wantKeys  []string
	}{
		{"pick two", []string{"Name", "播放"}, 2, []string{"Name", "播放"}},
		{"unknown field ignored", []string{"Name", "不存在"}, 1, []string{"Name"}},
		{"empty selection", []string{}, 0, nil},
		{"all fields", []string{"Name", "播放", "Tags"}, 3, []string{"Name", "播放", "Tags"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Subset(all, tt.names)
			if len(got) != tt.wantCount {
				t.Errorf("len = %d, want %d", len(got), tt.wantCount)
			}
			for _, k := range tt.wantKeys {
				if _, ok := got[k]; !ok {
					t.Errorf("missing key %q", k)
				}
			}
		})
	}
}

// ── splitCVs ───────────────────────────────────────────────────────────────

func TestSplitCVs(t *testing.T) {
	cvs := []fanjiao.CV{
		{Name: "主A", RoleName: "角A", CVType: 1},
		{Name: "协B", RoleName: "角B", CVType: 2},
		{Name: "主C", RoleName: "角C", CVType: 1},
	}

	mainCVs, mainRoles, suppCVs, suppRoles := splitCVs(cvs)

	assertSlice(t, "mainCVs", mainCVs, []string{"主A", "主C"})
	assertSlice(t, "mainRoles", mainRoles, []string{"角A", "角C"})
	assertSlice(t, "suppCVs", suppCVs, []string{"协B"})
	assertSlice(t, "suppRoles", suppRoles, []string{"角B"})
}

func TestSplitCVs_Empty(t *testing.T) {
	mainCVs, mainRoles, suppCVs, suppRoles := splitCVs(nil)
	if mainCVs != nil || mainRoles != nil || suppCVs != nil || suppRoles != nil {
		t.Errorf("expected all nil for empty input")
	}
}

// ── Assertion helpers ──────────────────────────────────────────────────────

func assertSlice(t *testing.T, name string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s len = %d, want %d; got %v", name, len(got), len(want), got)
		return
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %q, want %q", name, i, got[i], want[i])
		}
	}
}

// Property shape checkers — each returns a func(any) bool for table-driven use.

func isTitle(want string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		arr, ok := m["title"].([]H)
		if !ok || len(arr) == 0 {
			return false
		}
		text, ok := arr[0]["text"].(H)
		if !ok {
			return false
		}
		return text["content"] == want
	}
}

func isRichText(want string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		arr, ok := m["rich_text"].([]H)
		if !ok || len(arr) == 0 {
			return false
		}
		text, ok := arr[0]["text"].(H)
		if !ok {
			return false
		}
		return text["content"] == want
	}
}

func isNumber(want float64) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		return m["number"] == want
	}
}

func isSelect(want string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		sel, ok := m["select"].(H)
		if !ok {
			return false
		}
		return sel["name"] == want
	}
}

func isMultiSelectContaining(want string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		arr, ok := m["multi_select"].([]H)
		if !ok {
			return false
		}
		for _, item := range arr {
			if item["name"] == want {
				return true
			}
		}
		return false
	}
}

func isURL(want string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		return m["url"] == want
	}
}

func isFile(wantID string) func(any) bool {
	return func(v any) bool {
		m, ok := v.(H)
		if !ok {
			return false
		}
		arr, ok := m["files"].([]H)
		if !ok || len(arr) == 0 {
			return false
		}
		fu, ok := arr[0]["file_upload"].(H)
		if !ok {
			return false
		}
		return fu["id"] == wantID
	}
}
