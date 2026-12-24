package photos

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/photos/store/gen"
)

type Deps struct {
	Pool *pgxpool.Pool
}

type Module struct {
	q *gen.Queries
}

func New(deps Deps) *Module {
	return &Module{q: gen.New(deps.Pool)}
}

func (m *Module) PublicReader() contracts.PhotoReader {
	return &reader{q: m.q}
}

type reader struct {
	q *gen.Queries
}

func (r *reader) ListByAttachable(ctx context.Context, attachableType string, attachableID int64) ([]contracts.Photo, error) {
	rows, err := r.q.ListPhotosByAttachable(ctx, gen.ListPhotosByAttachableParams{
		AttachableType: attachableType,
		AttachableID:   attachableID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]contracts.Photo, len(rows))
	for i, row := range rows {
		out[i] = toContract(row)
	}
	return out, nil
}

func (r *reader) ListByAttachableIDs(ctx context.Context, attachableType string, attachableIDs []int64) (map[int64][]contracts.Photo, error) {
	out := make(map[int64][]contracts.Photo)
	if len(attachableIDs) == 0 {
		return out, nil
	}
	rows, err := r.q.ListPhotosByAttachableIDs(ctx, gen.ListPhotosByAttachableIDsParams{
		AttachableType: attachableType,
		Column2:        attachableIDs,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.AttachableID] = append(out[row.AttachableID], toContract(gen.ListPhotosByAttachableRow(row)))
	}
	return out, nil
}

func toContract(row gen.ListPhotosByAttachableRow) contracts.Photo {
	return contracts.Photo{
		ID:             row.ID,
		AttachableType: row.AttachableType,
		AttachableID:   row.AttachableID,
		Role:           row.Role,
		FilePath:       row.FilePath,
		ThumbPath:      row.ThumbPath,
		Width:          row.Width,
		Height:         row.Height,
		Nth:            row.Nth,
	}
}
