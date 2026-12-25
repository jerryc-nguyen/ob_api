package service

import (
	"context"
	"log/slog"
	"net/url"
	"strings"

	"ob_v2/api/internal/modules/book_parsers/tiki"
	"ob_v2/api/internal/platform/apperr"
)

type Parser interface {
	Source() string
	Supports(rawURL string) bool
	ParseURL(ctx context.Context, rawURL string) (tiki.ParsedBook, error)
}

type Service struct {
	parsers []Parser
	log     *slog.Logger
}

func New(parsers ...Parser) *Service {
	return &Service{parsers: parsers}
}

func (s *Service) SetLogger(log *slog.Logger) {
	s.log = log
}

func (s *Service) ParseBookURL(ctx context.Context, rawURL string) (tiki.ParsedBook, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return tiki.ParsedBook{}, apperr.Validation("Link sách không được để trống", nil)
	}
	if _, err := url.ParseRequestURI(trimmed); err != nil {
		return tiki.ParsedBook{}, apperr.Validation("Link sách không hợp lệ", err)
	}

	for _, p := range s.parsers {
		if p != nil && p.Supports(trimmed) {
			book, err := p.ParseURL(ctx, trimmed)
			if err != nil {
				if s.log != nil {
					s.log.Warn("book parser failed", "source", p.Source(), "url", trimmed, "error", err)
				}
				return tiki.ParsedBook{}, apperr.BadRequest("Không thể lấy thông tin sách từ link này", err)
			}
			return book, nil
		}
	}

	return tiki.ParsedBook{}, apperr.Validation("Hiện chỉ hỗ trợ lấy thông tin từ link sản phẩm tiki.vn", nil)
}
