package sanitizer

import (
	"regexp"

	"github.com/microcosm-cc/bluemonday"
)

var safeLinkTargetRe = regexp.MustCompile(`^(_blank|_self)$`)

type Sanitizer struct {
	ugc    *bluemonday.Policy
	strict *bluemonday.Policy
}

func New() *Sanitizer {
	ugc := bluemonday.UGCPolicy()
	ugc.AllowElements("h2", "h3", "hr", "figure", "figcaption")
	ugc.AllowAttrs("alt").Matching(bluemonday.Paragraph).OnElements("img")
	ugc.AllowAttrs("width", "height").Matching(bluemonday.NumberOrPercent).OnElements("img")
	ugc.AllowAttrs("target").Matching(safeLinkTargetRe).OnElements("a")
	ugc.AllowAttrs("rel").Matching(bluemonday.SpaceSeparatedTokens).OnElements("a")

	return &Sanitizer{
		ugc:    ugc,
		strict: bluemonday.StrictPolicy(),
	}
}

func (s *Sanitizer) CleanUGC(raw string) string {
	return s.ugc.Sanitize(raw)
}

func (s *Sanitizer) StripAll(raw string) string {
	return s.strict.Sanitize(raw)
}
