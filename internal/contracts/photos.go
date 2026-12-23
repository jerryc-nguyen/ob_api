package contracts

import "context"

type Photo struct {
	ID             int64
	AttachableType string
	AttachableID   int64
	Role           string
	FilePath       string
	ThumbPath      string
	Width          int32
	Height         int32
	Nth            int32
}

type PhotoDTO struct {
	ID       int64  `json:"id"`
	Role     string `json:"role"`
	URL      string `json:"url"`
	ThumbURL string `json:"thumb_url"`
	Width    int32  `json:"width"`
	Height   int32  `json:"height"`
	Nth      int32  `json:"nth"`
}

type PhotoReader interface {
	ListByAttachable(ctx context.Context, attachableType string, attachableID int64) ([]Photo, error)
	ListByAttachableIDs(ctx context.Context, attachableType string, attachableIDs []int64) (map[int64][]Photo, error)
}
