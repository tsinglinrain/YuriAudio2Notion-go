// service.go
package fanjiao

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"
)

// albumPageBaseURL 是 Fanjiao 公开专辑页的 URL 前缀, 拼上 albumID 即为该专辑的分享链接.
// 不走 env: Python 版也是硬编码, 不随部署环境变. 真要配置化再 lift 到 Config.
const albumPageBaseURL = "https://s.rela.me/c/1SqTNu?album_id="

// AlbumPackage 是 FanjiaoService 聚合后的专辑数据包。
type AlbumPackage struct {
	Album           *Album
	CVs             []CV
	Description     Description
	UpdateFrequency []string // Album.UpdateFrequency 经 FormatUpdateFrequency 格式化后的结果
	Source          string   // "改编"/"原创"——Description.Additional 是否含"原著"决定
	Commercial      string   // "商剧"/"非商"——Album.Price > 0 决定
	AlbumLink       string   // Fanjiao 公开专辑页 URL: albumPageBaseURL + albumID
}

// AudioPackage 是 FanjiaoService 聚合后的单集音频数据包。
type AudioPackage struct {
	Audio       *Audio
	Description AudioDescription
}

// Service 把 Client 的原子操作聚合成业务级操作。
// 为什么需要它？Client 方法和 API 一对一；业务层不关心"要调几次 API"。
type Service struct {
	client *Client
}

func NewService(client *Client) *Service {
	return &Service{client: client}
}

// FetchAlbumPackage 并发拉 Album + CV，再在本地解析 description。
func (s *Service) FetchAlbumPackage(ctx context.Context, albumID string) (*AlbumPackage, error) {
	var (
		album *Album
		cvs   []CV
	)

	// errgroup.WithContext 派生一个可取消的 ctx：
	// 任一 goroutine 返回 error，ctx 立刻被 cancel，其它 goroutine 的 HTTP 请求
	// 通过 context 自动打断——不白耗资源。
	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		a, err := s.client.FetchAlbum(gctx, albumID)
		if err != nil {
			return err
		}
		album = a
		return nil
	})

	g.Go(func() error {
		c, err := s.client.FetchCV(gctx, albumID)
		if err != nil {
			return err
		}
		cvs = c
		return nil
	})

	if err := g.Wait(); err != nil {
		return nil, err
	}

	desc := ParseDescription(album.Description)

	source := "原创"
	if strings.Contains(desc.Additional, "原著") {
		source = "改编"
	}
	commercial := "非商"
	if album.Price > 0 {
		commercial = "商剧"
	}

	return &AlbumPackage{
		Album:           album,
		CVs:             cvs,
		Description:     desc,
		UpdateFrequency: FormatUpdateFrequency(album.UpdateFrequency),
		Source:          source,
		Commercial:      commercial,
		AlbumLink:       albumPageBaseURL + albumID,
	}, nil
}

// FetchAudioPackage 拉指定专辑下某一集音频的数据包，并解析其 description。
//
// 注意签名是 (albumID string, audioID int) 而不是 url.URL：
// URL 解析（从 Notion payload 里提取 album_id / audio_id）是 handler 层的职责，
// service 层只关心业务标识。这与 FetchAlbumPackage 同款风格。
//
// 不能并发：Fanjiao /audio 接口返回**整张专辑所有音频**，得先拉完整列表才能 FindAudio。
func (s *Service) FetchAudioPackage(ctx context.Context, albumID string, audioID string) (*AudioPackage, error) {
	audios, err := s.client.FetchAudios(ctx, albumID)
	if err != nil {
		return nil, err
	}
	audioIDInt, err := strconv.Atoi(audioID)
	if err != nil {
		return nil, fmt.Errorf("invalid audioID %q: %w", audioID, err)
	}
	audio, ok := FindAudio(audios, audioIDInt)
	if !ok {
		// "找不到"是业务正常错——用 error 而不是 panic，让 handler 决定回 404 还是 500
		return nil, fmt.Errorf("audio %s not found in album %s", audioID, albumID)
	}
	return &AudioPackage{
		Audio:       audio,
		Description: ParseAudioDescription(audio.Description),
	}, nil
}
