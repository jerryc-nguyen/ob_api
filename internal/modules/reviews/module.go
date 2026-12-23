package reviews

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/handler"
	"ob_v2/api/internal/modules/reviews/service"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/sanitizer"
)

type Deps struct {
	Pool             *pgxpool.Pool
	TxManager        db.TxManager
	RiverClient      *river.Client[pgx.Tx]
	UserReader       contracts.UserReader
	BookReader       contracts.BookReader
	CollectionReader contracts.CollectionReader
	PhotoReader      contracts.PhotoReader
	UploadTracker    contracts.UploadTracker
	PhotoHost        string
	Sanitizer        *sanitizer.Sanitizer
	Logger           *slog.Logger
}

type Module struct {
	handler     *handler.ReviewHandler
	public      *PublicStatsReader
	commentHook *ReviewCommentHook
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
		service.NewRiverJobInserter(deps.RiverClient),
		deps.UserReader,
		deps.BookReader,
		deps.CollectionReader,
	)
	svc.SetUploadTracker(deps.UploadTracker)

	rh := handler.NewReviewHandler(svc, deps.Sanitizer, deps.Logger)
	rh.SetPhotoHost(deps.PhotoHost)
	rh.SetPhotoReader(deps.PhotoReader)

	return &Module{
		handler:     rh,
		public:      NewPublicStatsReader(queries),
		commentHook: NewReviewCommentHook(queries),
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	handler.RegisterRoutes(v1, m.handler, verifier)
}

func (m *Module) PublicStatsReader() contracts.ReviewStatsReader {
	return m.public
}

func (m *Module) CommentTargetHook() contracts.CommentTargetHook {
	return m.commentHook
}
