package sanitizer

import "github.com/microcosm-cc/bluemonday"

type Sanitizer struct {
	ugc    *bluemonday.Policy
	strict *bluemonday.Policy
}

func New() *Sanitizer {
	return &Sanitizer{
		ugc:    bluemonday.UGCPolicy(),
		strict: bluemonday.StrictPolicy(),
	}
}

func (s *Sanitizer) CleanUGC(raw string) string {
	return s.ugc.Sanitize(raw)
}

func (s *Sanitizer) StripAll(raw string) string {
	return s.strict.Sanitize(raw)
}
