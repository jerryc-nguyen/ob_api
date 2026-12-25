package tiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const defaultTimeout = 10 * time.Second

var (
	productPathRe = regexp.MustCompile(`-p(\d+)\.html$`)
	nextDataRe    = regexp.MustCompile(`(?s)<script[^>]*id="__NEXT_DATA__"[^>]*>(.*?)</script>`)
)

type ParsedBook struct {
	SourceKey     string
	Name          string
	Author        string
	Isbn13        *int64
	Description   string
	CoverImageURL string
	ImageURLs     []string
	Publisher     string
	Company       string
	Translator    string
	PageCount     *int32
	Size          string
	CoverType     string
	PublishedAt   *time.Time
}

type Parser struct {
	httpClient *http.Client
}

func NewParser(httpClient *http.Client) *Parser {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	return &Parser{httpClient: httpClient}
}

func (p *Parser) Source() string {
	return "tiki"
}

func (p *Parser) Supports(rawURL string) bool {
	u, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host != "tiki.vn" && host != "www.tiki.vn" && host != "m.tiki.vn" {
		return false
	}
	return productPathRe.MatchString(u.Path)
}

func (p *Parser) ParseURL(ctx context.Context, rawURL string) (ParsedBook, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(rawURL), nil)
	if err != nil {
		return ParsedBook{}, fmt.Errorf("build tiki request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "vi-VN,vi;q=0.9,en-US;q=0.8,en;q=0.7")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return ParsedBook{}, fmt.Errorf("fetch tiki page: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ParsedBook{}, fmt.Errorf("tiki returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return ParsedBook{}, fmt.Errorf("read tiki response: %w", err)
	}

	return ParseHTML(body)
}

type nextDataPayload struct {
	Props struct {
		InitialState struct {
			ProductV2 struct {
				ProductData struct {
					Response struct {
						Data tikiProductData `json:"data"`
					} `json:"response"`
				} `json:"productData"`
			} `json:"productv2"`
		} `json:"initialState"`
	} `json:"props"`
}

type tikiProductData struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	ThumbnailURL string `json:"thumbnail_url"`
	Authors      []struct {
		Name string `json:"name"`
	} `json:"authors"`
	Images []struct {
		BaseURL   string `json:"base_url"`
		LargeURL  string `json:"large_url"`
		MediumURL string `json:"medium_url"`
	} `json:"images"`
	Specifications []struct {
		Attributes []struct {
			Code  string          `json:"code"`
			Value json.RawMessage `json:"value"`
		} `json:"attributes"`
	} `json:"specifications"`
}

func ParseHTML(htmlBytes []byte) (ParsedBook, error) {
	m := nextDataRe.FindSubmatch(htmlBytes)
	if len(m) < 2 {
		return ParsedBook{}, errors.New("missing __NEXT_DATA__ script")
	}

	var payload nextDataPayload
	if err := json.Unmarshal(m[1], &payload); err != nil {
		return ParsedBook{}, fmt.Errorf("decode __NEXT_DATA__: %w", err)
	}

	data := payload.Props.InitialState.ProductV2.ProductData.Response.Data
	if data.ID <= 0 || strings.TrimSpace(data.Name) == "" {
		return ParsedBook{}, errors.New("tiki product data not found in __NEXT_DATA__")
	}

	authorNames := make([]string, 0, len(data.Authors))
	for _, a := range data.Authors {
		if name := collapseSpaces(a.Name); name != "" {
			authorNames = append(authorNames, name)
		}
	}

	imageURLs := extractImageURLs(data.Images)
	coverURL := strings.TrimSpace(data.ThumbnailURL)
	if len(imageURLs) > 0 {
		coverURL = imageURLs[0]
	} else if coverURL != "" {
		imageURLs = []string{coverURL}
	}

	out := ParsedBook{
		SourceKey:     "tiki_" + strconv.FormatInt(data.ID, 10),
		Name:          strings.TrimSpace(data.Name),
		Author:        strings.Join(authorNames, ", "),
		Description:   strings.TrimSpace(data.Description),
		CoverImageURL: coverURL,
		ImageURLs:     imageURLs,
	}

	for _, spec := range data.Specifications {
		for _, attr := range spec.Attributes {
			var rawStr string
			if err := json.Unmarshal(attr.Value, &rawStr); err != nil {
				continue
			}
			val := collapseSpaces(rawStr)
			if val == "" {
				continue
			}
			switch attr.Code {
			case "manufacturer":
				out.Publisher = val
			case "publisher_vn":
				out.Company = val
			case "dich_gia":
				out.Translator = val
			case "number_of_page":
				if n, err := strconv.ParseInt(val, 10, 32); err == nil && n > 0 {
					v := int32(n)
					out.PageCount = &v
				}
			case "dimensions":
				out.Size = val
			case "book_cover":
				out.CoverType = val
			case "publication_date":
				if t, ok := parsePublicationDate(val); ok {
					out.PublishedAt = &t
				}
			case "isbn13", "isbn":
				digits := extractDigits(val)
				if len(digits) == 13 {
					if n, err := strconv.ParseInt(digits, 10, 64); err == nil {
						out.Isbn13 = &n
					}
				}
			}
		}
	}

	return out, nil
}

func extractImageURLs(images []struct {
	BaseURL   string `json:"base_url"`
	LargeURL  string `json:"large_url"`
	MediumURL string `json:"medium_url"`
}) []string {
	seen := make(map[string]struct{}, len(images))
	out := make([]string, 0, len(images))
	for _, img := range images {
		u := firstNonEmpty(img.LargeURL, img.BaseURL, img.MediumURL)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func parsePublicationDate(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func extractDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
