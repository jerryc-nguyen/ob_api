package collections

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/handler"
	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/db"
)

type Deps struct {
	Pool        *pgxpool.Pool
	TxManager   db.TxManager
	RiverClient *river.Client[pgx.Tx]
	UserReader  contracts.UserReader
	BookReader  contracts.BookReader
	PhotoHost   string
	Logger      *slog.Logger
}

type Module struct {
	handler *handler.CollectionHandler
	public  *PublicCollectionReader
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}
	svc := service.New(queries, withTx, deps.TxManager, deps.UserReader, deps.BookReader)
	svc.SetRiverClient(deps.RiverClient)

	ch := handler.NewCollectionHandler(svc, deps.Logger)
	ch.SetPhotoHost(deps.PhotoHost)

	return &Module{
		handler: ch,
		public:  NewPublicCollectionReader(queries, deps.UserReader),
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.handler, verifier)
}

func (m *Module) PublicReader() contracts.CollectionReader {
	return m.public
}
