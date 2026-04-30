package notion

import "time"

// property.go 是一组**构造器函数**, 把常用业务值打包成 Notion property body.
// 返回的都是 map[string]any, 可以直接塞进 Properties map.
//
// 用法：
//   props := notion.Properties{
//       string(notionfields.AlbumName): notion.Title("某某广播剧"),
//       string(notionfields.AlbumPlay): notion.Number(12345),
//       string(notionfields.AlbumTags): notion.MultiSelect([]string{"现代", "都市"}),
//   }
//   client.UpdatePage(ctx, pageID, props)

type H = map[string]any

// Title 构造 title 字段.每个 database 有且仅有一个 title 字段(通常是 Name).
func Title(text string) H {
	return H{
		"title": []H{
			{"text": H{"content": text}},
		},
	}
}

// RichText 构造 rich_text 字段(简介、歌词等长文本).
func RichText(text string) H {
	return H{
		"rich_text": []H{
			{"text": H{"content": text}},
		},
	}
}

// Number 构造 number 字段.传 int 时请显式 float64(n)——Go 不做隐式数值转换.
func Number(n float64) H {
	return H{"number": n}
}

// Select 构造 select(单选)字段；空字符串会写成 null, 等于清空该字段.
func Select(name string) H {
	if name == "" {
		return H{"select": nil}
	}
	return H{"select": H{"name": name}}
}

// MultiSelect 构造 multi_select(多选)字段.空 slice 发送空数组, 等于清空.
func MultiSelect(names []string) H {
	items := make([]H, len(names))
	for i, name := range names {
		items[i] = H{"name": name}
	}
	return H{"multi_select": items}
}

// URL 构造 url 字段.
func URL(u string) H {
	return H{"url": u}
}

// Date 构造 date 字段.start 用 time.RFC3339.
func Date(start time.Time) H {
	return H{
		"date": H{
			"start": start,
		},
	}
}

// UploadedFile 构造 files 字段, 引用一个之前已通过 client.UploadFileFromURL
// 上传到 Notion 的 file_upload_id.
//
// Notion API body 形状：
//   {"files": [{"name": "...", "type": "file_upload", "file_upload": {"id": "..."}}]}
//
// 注意 file_upload 是 object 不是字符串——之前我把它写错了，会被 Notion 拒.
func UploadedFile(name, fileUploadID string) H {
	return H{
		"files": []H{
			{
				"name": name,
				"type": "file_upload",
				"file_upload": H{
					"id": fileUploadID,
				},
			},
		},
	}
}
