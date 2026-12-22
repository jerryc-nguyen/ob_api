package books

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/handler"
	"ob_v2/api/internal/modules/books/service"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/sanitizer"
)

type Deps struct {
	Pool        *pgxpool.Pool
	TxManager   db.TxManager
	RiverClient *river.Client[pgx.Tx]
	UserReader  contracts.UserReader
	Sanitizer   *sanitizer.Sanitizer
	Logger      *slog.Logger
}

type Module struct {
	bookHandler   *handler.BookHandler
	myBookHandler *handler.MyBookHandler
	public        *PublicBookReader
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}
	svc := service.New(queries, withTx, deps.TxManager, deps.UserReader)
	svc.SetRiverClient(deps.RiverClient)

	return &Module{
		bookHandler:   handler.NewBookHandler(svc, deps.Sanitizer, deps.Logger),
		myBookHandler: handler.NewMyBookHandler(svc, deps.Sanitizer, deps.Logger),
		public:        NewPublicBookReader(queries),
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.bookHandler, m.myBookHandler, verifier)
}

func (m *Module) PublicReader() contracts.BookReader {
	return m.public
}

func (m *Module) SetCollectionReader(cr contracts.CollectionReader) {
	m.bookHandler.SetCollectionReader(cr)
}

func (m *Module) SetReviewStatsReader(rr contracts.ReviewStatsReader) {
	m.bookHandler.SetReviewStatsReader(rr)
}
