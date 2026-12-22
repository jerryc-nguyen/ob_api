package contracts

import (
	"context"
	"time"
)

type Actor struct {
	UserID int64
	Role   string
}

type actorCtxKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorCtxKey{}, actor)
}

func ActorFromContext(ctx context.Context) (Actor, bool) {
	actor, ok := ctx.Value(actorCtxKey{}).(Actor)
	return actor, ok && actor.UserID > 0
}

type TokenVerifier interface {
	Verify(token string) (Actor, error)
}

type UserSummary struct {
	ID                  int64
	Name                string
	Slug                string
	AvatarURL           string
	Email               string
	About               string
	City                string
	Role                string
	AvailableBooksCount int32
	CreatedAt           time.Time
}

type UserReader interface {
	GetByID(ctx context.Context, id int64) (UserSummary, error)
	GetByIDs(ctx context.Context, ids []int64) (map[int64]UserSummary, error)
	GetBySlug(ctx context.Context, slug string) (UserSummary, error)
}
