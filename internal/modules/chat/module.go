package chat

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/handler"
	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/service"
	"ob_v2/api/internal/modules/chat/store/gen"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type Deps struct {
	Pool            *pgxpool.Pool
	TxManager       db.TxManager
	UserReader      contracts.UserReader
	PhotoHost       string
	AvatarPresenter *mediakit.AvatarPresenter
	Sanitizer       *sanitizer.Sanitizer
	Logger          *slog.Logger
}

type Module struct {
	handler    *handler.ChatHandler
	sseHandler *handler.SSEHandler
	hub        *realtime.Hub
	listener   *realtime.PGListener
}

type pgPublisher struct {
	pool     *pgxpool.Pool
	listener *realtime.PGListener
}

func (p *pgPublisher) Publish(ctx context.Context, db gen.DBTX, recipients []int64, ev realtime.Event, fallback realtime.Event) error {
	if db == nil && p.pool != nil {
		return p.listener.Notify(ctx, p.pool, recipients, ev, fallback)
	}
	return p.listener.Notify(ctx, db, recipients, ev, fallback)
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}

	hub := realtime.NewHub()
	listener := realtime.NewPGListener(deps.Pool, hub, deps.Logger)
	pub := &pgPublisher{pool: deps.Pool, listener: listener}

	svc := service.New(
		queries,
		withTx,
		deps.TxManager,
		deps.UserReader,
		deps.Sanitizer,
		pub,
	)
	avatarPresenter := deps.AvatarPresenter
	if avatarPresenter == nil {
		avatarPresenter = mediakit.NewAvatarPresenter(deps.PhotoHost, mediakit.DefaultAvatars{})
	}
	svc.SetPhotoHost(deps.PhotoHost)
	svc.SetAvatarPresenter(avatarPresenter)

	return &Module{
		handler:    handler.NewChatHandler(svc, deps.Logger),
		sseHandler: handler.NewSSEHandler(hub, svc, nil, deps.Logger),
		hub:        hub,
		listener:   listener,
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	m.sseHandler.SetVerifier(verifier)
	handler.RegisterRoutes(v1, m.handler, m.sseHandler, verifier)
}

func (m *Module) Start(ctx context.Context) {
	go m.listener.Start(ctx)
}

func (m *Module) Close() {
	m.hub.CloseAll()
}
