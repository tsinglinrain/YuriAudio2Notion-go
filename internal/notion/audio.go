// audio.go —— 把 fanjiao.AudioPackage 翻译成 Notion page properties。
// 纯函数，适合表驱动单元测试。
package notion

import (
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

// BuildAudioProperties 根据 Fanjiao 聚合数据构造 Notion 页面属性。
// 要求 pkg 非 nil 且 pkg.Audio 非 nil——调用方保证。
//
// coverID 是上传 audio cover 后拿到的 Notion file_upload_id;
// 空字符串表示"该字段不写"(handler 上传失败时会传空).
func BuildAudioProperties(pkg *fanjiao.AudioPackage, coverID string) Properties {
	audio := pkg.Audio
	desc := pkg.Description

	// 始终写入的字段——空值让 Notion 把 cell 清空（Select→null、MultiSelect→[]）。
	props := Properties{
		string(notionfields.AudioName):        Title(audio.Name),
		string(notionfields.AudioPublishDate): Date(audio.PublishDate),
		string(notionfields.AudioPlay):        Number(float64(audio.Play)),
		string(notionfields.AudioPlatform):    MultiSelect([]string{defaultPlatform}),
		string(notionfields.AudioDescription): RichText(audio.Description),
		string(notionfields.AudioSinger):      MultiSelect(desc.Singer),
		string(notionfields.AudioLyricist):    MultiSelect(desc.Lyricist),
		string(notionfields.AudioComposer):    MultiSelect(desc.Composer),
		string(notionfields.AudioArranger):    MultiSelect(desc.Arranger),
		string(notionfields.AudioMixer):       MultiSelect(desc.Mixer),
		string(notionfields.AudioLyrics):      RichText(desc.Lyrics),
	}

	if coverID != "" {
		props[string(notionfields.AudioCover)] = UploadedFile("cover", coverID)
	}

	return props
}
