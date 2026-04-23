package notionfields

type AudioField string

const (
	AudioName            AudioField = "Name"
	AudioCover           AudioField = "Cover"
	AudioPlay            AudioField = "播放"
	AudioPublishDate     AudioField = "Publish Date"
	AudioDescription     AudioField = "Description"
	AudioLyrics          AudioField = "Lyrics"
	AudioPlatform        AudioField = "Platform"
	AudioSinger          AudioField = "演唱"
	AudioLyricist        AudioField = "作词"
	AudioComposer        AudioField = "作曲"
	AudioArranger        AudioField = "编曲"
	AudioMixer           AudioField = "混音"
	AudioURL             AudioField = "Audio_URL"
	AudioUpdateSelection AudioField = "UpdateAudioSelection"
)
