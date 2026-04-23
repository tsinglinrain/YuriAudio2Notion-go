// service.go
package fanjiao

import (
	"context"

	"golang.org/x/sync/errgroup"
)

// AlbumPackage 是 FanjiaoService 聚合后的一次性数据包。
type AlbumPackage struct {
	Album       *Album
	CVs         []CV
	Description Description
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

	return &AlbumPackage{
		Album:       album,
		CVs:         cvs,
		Description: ParseDescription(album.Description),
	}, nil
}
