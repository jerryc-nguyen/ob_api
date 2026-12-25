package comments

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/handler"
	"ob_v2/api/internal/modules/comments/service"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/db"
)

type Deps struct {
	Pool        *pgxpool.Pool
	TxManager   db.TxManager
	UserReader  contracts.UserMentionReader
	TargetHooks map[string]contracts.CommentTargetHook
	PhotoHost   string
	Logger      *slog.Logger
}

type Module struct {
	handler *handler.CommentHandler
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}
	svc := service.New(
		queries,
		withTx,
		deps.TxManager,
		deps.UserReader,
		deps.TargetHooks,
	)

	ch := handler.NewCommentHandler(svc, deps.Logger)
	ch.SetPhotoHost(deps.PhotoHost)

	return &Module{
		handler: ch,
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.handler, verifier)
}
