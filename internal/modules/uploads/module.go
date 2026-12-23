package uploads

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/config"
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/uploads/handler"
	"ob_v2/api/internal/modules/uploads/service"
	"ob_v2/api/internal/modules/uploads/store/gen"
)

type Deps struct {
	Pool   *pgxpool.Pool
	Config config.Config
	Logger *slog.Logger
}

type Module struct {
	handler *handler.UploadHandler
	public  *PublicUploadTracker
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}

	var presigner service.Presigner
	if p := newS3Presigner(deps.Config); p != nil {
		presigner = p
	}

	svc := service.New(queries, withTx, presigner, deps.Config.DOSpacesPublicHost)
	uh := handler.NewUploadHandler(svc, deps.Logger)

	return &Module{
		handler: uh,
		public:  NewPublicUploadTracker(svc),
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.handler, verifier)
}

func (m *Module) PublicTracker() contracts.UploadTracker {
	return m.public
}
