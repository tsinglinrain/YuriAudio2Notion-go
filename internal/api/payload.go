// Package api 负责 HTTP 路由、中间件、handler。
// 依赖 internal/fanjiao + internal/notion + internal/config，
// 自己不持业务逻辑——只做"HTTP ↔ 业务层"的翻译。路由框架用 gin。
package api

// DataSourceWebhook 是 Notion 数据源按钮发来的 payload 外壳。
// Notion 会把整个页面对象塞进 data 字段里。
//
// 我们只声明实际用到的字段——encoding/json 对多余字段默认宽松，
// 没声明的会被丢掉（见 learning.md "struct 像过滤模板"）。
type DataSourceWebhook struct {
	Data DataSourcePayload `json:"data"`
}

// DataSourcePayload 是 Notion 页面对象的简化视图。
//
// ID 上的 `binding:"required"` 是 gin 的校验 tag (底层是 go-playground/validator):
// c.ShouldBindJSON 解码完会递归检查嵌套 struct, 空串 → 返回 validator.ValidationErrors.
// 一个字段可以挂多个 tag, 用空格分隔: `json:"id" binding:"required"`.
type DataSourcePayload struct {
	ID         string               `json:"id" binding:"required"` // 页面 UUID
	Properties DataSourceProperties `json:"properties"`
}

// DataSourceProperties 只声明我们会读的字段。
// 其他属性（Name / Tags / 播放 ...）Notion 也会在 payload 里带过来，
// 但这个 handler 用不到，索性不声明。
type DataSourceProperties struct {
	FanjiaoAlbumID       NumberProp      `json:"FanjiaoAlbumID"`
	AudioURL             URLProp         `json:"Audio_URL"`
	UpdateSelection      MultiSelectProp `json:"Update_selection"`
	UpdateAudioSelection MultiSelectProp `json:"UpdateAudioSelection"`
}

// NumberProp 是 Notion number 字段在 payload 里的形状：
//
//	{"FanjiaoAlbumID": {"id": "...", "type": "number", "number": 12345}}
//
// Number 用 *int 是为了区分"字段缺失"和"字段值是 0"——见 learning.md
// JSON 章节 "区分缺失和零值"。
type NumberProp struct {
	Number *int `json:"number"`
}

// URLProp 是 Notion Audio_URL 字段在 payload 里的形状：
//
//	{"Audio_URL": {"id": "...", "type": "url", "url": "https://..."}}
//
// JSON 章节 "区分缺失和零值"。
type URLProp struct {
	URL string `json:"url"`
}

// MultiSelectProp 是 Notion multi_select 字段在 payload 里的形状：
//
//	{"Update_selection": {"id": "...", "type": "multi_select",
//	                      "multi_select": [{"name": "播放"}, {"name": "Tags"}]}}
type MultiSelectProp struct {
	MultiSelect []SelectOption `json:"multi_select"`
}

// SelectOption 是 multi_select 列表里的单个 item——只保留 name，其他（id/color）忽略。
type SelectOption struct {
	Name string `json:"name"`
}

// Names 取 multi_select 各 option 的 name，扁平成 []string。
// 方便传给下游筛选（notion.Subset）。
func (m MultiSelectProp) Names() []string {
	names := make([]string, len(m.MultiSelect))
	for i, opt := range m.MultiSelect {
		names[i] = opt.Name
	}
	return names
}
