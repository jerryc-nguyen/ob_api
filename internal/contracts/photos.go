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

type PhotoReader interface {
	ListByAttachable(ctx context.Context, attachableType string, attachableID int64) ([]Photo, error)
	ListByAttachableIDs(ctx context.Context, attachableType string, attachableIDs []int64) (map[int64][]Photo, error)
}
