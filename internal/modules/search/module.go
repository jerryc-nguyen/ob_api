package search

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/handler"
	"ob_v2/api/internal/modules/search/service"
	"ob_v2/api/internal/modules/search/store/gen"
)

type Deps struct {
	Pool       *pgxpool.Pool
	BookReader contracts.BookReader
	UserReader contracts.UserReader
	PhotoHost  string
	Logger     *slog.Logger
}

type Module struct {
	handler *handler.SearchHandler
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	svc := service.New(queries, deps.BookReader, deps.UserReader)
	sh := handler.NewSearchHandler(svc, deps.Logger)
	sh.SetPhotoHost(deps.PhotoHost)
	return &Module{
		handler: sh,
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup) {
	handler.RegisterRoutes(v1, m.handler)
}
