package fanjiao

import "time"

// envelope 是 Fanjiao 所有接口共用的外层包装（code / message / data）。
// 小写开头 = 包私有：外部拿到的应该是解包后的业务数据，不需要看到 envelope。
type envelope[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

// Album 是专辑接口 data 字段的内容。
// 只声明业务用得上的字段——响应里多余的字段 encoding/json 会自动忽略。
type Album struct {
	Name            string    `json:"name"`
	AuthorName      string    `json:"author_name"` // 原著作者
	UpName          string    `json:"up_name"`
	Description     string    `json:"description"`
	Cover           string    `json:"cover"`      // 竖版封面
	Horizontal      string    `json:"horizontal"` // 横版封面
	Square          string    `json:"square"`     // 方版封面
	Play            int       `json:"play"`       // 播放数
	Liked           int       `json:"liked"`      // 追剧数
	Price           int       `json:"ori_price"`
	PublishDate     time.Time `json:"publish_date"`     // RFC3339，encoding/json 直接解析
	UpdateFrequency string    `json:"update_frequency"` // e.g. "周更"
	Tags            AlbumTags `json:"tags"`
}

type CVList struct {
	CVs   []CV `json:"cv_list"` // 字段为 CVs, tag 是cv_list
	Total int  `json:"total"`
}

type CV struct {
	Name     string `json:"name"`
	RoleName string `json:"role_name"`
	CVType   int    `json:"cv_type"` // cv_type == 1, 主役; 2, 协役
}

type Audio struct {
	AudioID     int       `json:"audio_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Cover       string    `json:"cover"`  // 竖版封面 (回退用)
	CoverSquare string    `json:"square"` // 方版封面 (Notion 卡片首选)
	PublishDate time.Time `json:"publish_date"`
	Play        int       `json:"play"`
	Subtitle    string    `json:"subtitle"`
}

// audioData 是 /audio/web/data 接口 data 字段的形状——服务端响应是整张专辑结构,
// 但 audios_list 已按 audio_id 过滤到目标那一集, 我们只声明 audios_list,
// 其余 album 级字段 (name/cover/...) 用不上, encoding/json 自动忽略.
//
// 小写包私有: 纯 wire 中间型, 不该泄露到包外 (参 CVList 的角色).
type audioData struct {
	AudiosList []Audio `json:"audios_list"`
}

// IsMain 是否主役（把业务语义包一层，调用方不用记 1/2 的含义）。
func (c *CV) IsMain() bool { return c.CVType == 1 }

// AlbumTags 聚合三类标签。rank_tag 目前不用，暂不声明。
type AlbumTags struct {
	ContentTag []Tag `json:"content_tag"`
	StyleTag   []Tag `json:"style_tag"`
}

// Tag 是单个标签项。响应里还有 rank_type/weight 等字段，本项目用不上，略。
type Tag struct {
	Name string `json:"name"`
}
