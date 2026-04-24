// album.go —— 把 fanjiao.AlbumPackage 翻译成 Notion page properties。
// 纯函数，适合表驱动单元测试。
package notion

import (
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

const (
	defaultPlatform = "饭角"
)

// BuildAlbumProperties 根据 Fanjiao 聚合数据构造 Notion 页面属性。
// 要求 pkg 非 nil 且 pkg.Album 非 nil——调用方保证。
func BuildAlbumProperties(pkg *fanjiao.AlbumPackage) Properties {
	album := pkg.Album
	desc := pkg.Description
	mainCVs, mainRoles, suppCVs, suppRoles := splitCVs(pkg.CVs)

	// 始终写入的字段——空值让 Notion 把 cell 清空（Select→null、MultiSelect→[]）。
	props := Properties{
		string(notionfields.AlbumName):                  Title(album.Name),
		string(notionfields.AlbumDescriptionMain):       RichText(desc.Main),
		string(notionfields.AlbumDescriptionAdditional): RichText(desc.Additional),
		string(notionfields.AlbumPublishDate):           Date(album.PublishDate),
		string(notionfields.AlbumPlay):                  Number(float64(album.Play)),
		string(notionfields.AlbumLiked):                 Number(float64(album.Liked)),
		string(notionfields.AlbumPrice):                 Number(float64(album.Price)),
		string(notionfields.AlbumEpisodeCount):          Number(float64(desc.EpisodeCount)),
		string(notionfields.AlbumAuthor):                Select(album.AuthorName),
		string(notionfields.AlbumUpName):                Select(album.UpName),
		string(notionfields.AlbumUpdateFreq):            MultiSelect([]string{album.UpdateFrequency}),
		string(notionfields.AlbumTags):                  MultiSelect(desc.Tags),
		string(notionfields.AlbumMainCV):                MultiSelect(mainCVs),
		string(notionfields.AlbumMainCVRole):            MultiSelect(mainRoles),
		string(notionfields.AlbumSupportingCV):          MultiSelect(suppCVs),
		string(notionfields.AlbumSupportingCVRole):      MultiSelect(suppRoles),
		string(notionfields.AlbumPlatform):              MultiSelect([]string{defaultPlatform}),
	}

	// 有值才写的字段——Notion 对空 URL / 零时间会返回 400。
	// if album.Cover != "" {
	// 	props[string(notionfields.AlbumCover)] = ExternalFile(album.Cover)
	// }
	// if album.Horizontal != "" {
	// 	props[string(notionfields.AlbumCoverHorizontal)] = ExternalFile(album.Horizontal)
	// }
	// if album.Square != "" {
	// 	props[string(notionfields.AlbumCoverSquare)] = ExternalFile(album.Square)
	// }

	return props
}

// Subset 返回 all 里 key 在 names 中的那些条目组成的新 Properties。
// 不在 all 里的 name 静默跳过（可能是调用方传了未识别的字段名，或 builder 里没覆盖到的字段）。
//
// 用于部分更新场景：先 BuildAlbumProperties 出完整 props，再用 Subset 按用户勾选挑出一部分。
func Subset(all Properties, names []string) Properties {
	out := make(Properties, len(names))
	for _, n := range names {
		if v, ok := all[n]; ok {
			out[n] = v
		}
	}
	return out
}

// splitCVs 按 IsMain 把 CV 列表拆成主役/协役两组；
// 返回的四个 slice 按索引对齐：mainCVs[i] 饰演 mainRoles[i]。
func splitCVs(cvs []fanjiao.CV) (mainCVs, mainRoles, suppCVs, suppRoles []string) {
	for i := range cvs {
		cv := &cvs[i] // 见 learning.md 分层与职责：用 &cvs[i] 而非 range 副本
		if cv.IsMain() {
			mainCVs = append(mainCVs, cv.Name)
			mainRoles = append(mainRoles, cv.RoleName)
		} else {
			suppCVs = append(suppCVs, cv.Name)
			suppRoles = append(suppRoles, cv.RoleName)
		}
	}
	return
}
