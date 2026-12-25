package book_parsers

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/book_parsers/handler"
	"ob_v2/api/internal/modules/book_parsers/service"
	"ob_v2/api/internal/modules/book_parsers/tiki"
	"ob_v2/api/internal/platform/sanitizer"
)

type Deps struct {
	HTTPClient *http.Client
	Sanitizer  *sanitizer.Sanitizer
	Logger     *slog.Logger
}

type Module struct {
	handler *handler.Handler
}

func New(deps Deps) *Module {
	tikiParser := tiki.NewParser(deps.HTTPClient)
	svc := service.New(tikiParser)
	svc.SetLogger(deps.Logger)
	h := handler.New(svc, deps.Sanitizer, deps.Logger)
	return &Module{handler: h}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.handler, verifier)
}
