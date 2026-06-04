// FindAudio 在列表里按 audio_id 查找某一集；
// 返回 (ok=false) 表示没找到，模仿 map lookup `v, ok := m[k]` 的惯用法。
package fanjiao

func FindAudio(audios []Audio, audioID int) (*Audio, bool) {
	for i := range audios {
		if audios[i].AudioID == audioID {
			return &audios[i], true
		}
	}
	return nil, false
}
