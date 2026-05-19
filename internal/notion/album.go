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

// AlbumCoverIDs 持有 3 个 cover 变体的 Notion file_upload_id.
// 任一为空表示"该字段不写"——handler 上传失败时静默跳过, 让其他字段照常更新.
type AlbumCoverIDs struct {
	Cover      string // 竖版
	Horizontal string // 横版
	Square     string // 方版
}

// BuildAlbumProperties 根据 Fanjiao 聚合数据构造 Notion 页面属性。
// 要求 pkg 非 nil 且 pkg.Album 非 nil——调用方保证。
//
// covers 是上传 cover 后拿到的 file_upload_id 集合.调用方负责先调
// notion.Client.UploadFileFromURL 把图传上去,再把 IDs 传进来.
// 这样这个函数仍是纯函数,可以单测.
func BuildAlbumProperties(pkg *fanjiao.AlbumPackage, covers AlbumCoverIDs) Properties {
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
		string(notionfields.AlbumSource):                Select(pkg.Source),
		string(notionfields.AlbumCommercial):            Select(pkg.Commercial),
		string(notionfields.AlbumUpdateFreq):            MultiSelect(pkg.UpdateFrequency),
		string(notionfields.AlbumTags):                  MultiSelect(desc.Tags),
		string(notionfields.AlbumMainCV):                MultiSelect(mainCVs),
		string(notionfields.AlbumMainCVRole):            MultiSelect(mainRoles),
		string(notionfields.AlbumSupportingCV):          MultiSelect(suppCVs),
		string(notionfields.AlbumSupportingCVRole):      MultiSelect(suppRoles),
		string(notionfields.AlbumPlatform):              MultiSelect([]string{defaultPlatform}),
		string(notionfields.AlbumLink):                  URL(pkg.AlbumLink),
	}

	// 有 file_upload_id 才写——empty 表示上传失败/跳过,不覆盖 Notion 现有值.
	if covers.Cover != "" {
		props[string(notionfields.AlbumCover)] = UploadedFile("cover", covers.Cover)
	}
	if covers.Horizontal != "" {
		props[string(notionfields.AlbumCoverHorizontal)] = UploadedFile("cover_horizontal", covers.Horizontal)
	}
	if covers.Square != "" {
		props[string(notionfields.AlbumCoverSquare)] = UploadedFile("cover_square", covers.Square)
	}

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
