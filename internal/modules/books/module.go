package books

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/bookmark"
	"ob_v2/api/internal/modules/books/catalog"
	"ob_v2/api/internal/modules/books/library"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/middleware"
	"ob_v2/api/internal/platform/sanitizer"
)

type Deps struct {
	Pool        *pgxpool.Pool
	TxManager   db.TxManager
	RiverClient *river.Client[pgx.Tx]
	UserReader  contracts.UserReader
	PhotoReader contracts.PhotoReader
	PhotoHost   string
	Sanitizer   *sanitizer.Sanitizer
	Logger      *slog.Logger
}

type Module struct {
	catalogHandler  *catalog.Handler
	libraryService  *library.Service
	libraryHandler  *library.Handler
	bookmarkService *bookmark.Service
	bookmarkHandler *bookmark.Handler
	public          *PublicBookReader
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}

	catSvc := catalog.NewService(queries)
	catHandler := catalog.NewHandler(catSvc, deps.Sanitizer, deps.Logger)
	catHandler.SetPhotoHost(deps.PhotoHost)
	catHandler.SetPhotoReader(deps.PhotoReader)

	libSvc := library.NewService(queries, withTx, deps.TxManager, deps.UserReader)
	libSvc.SetRiverClient(deps.RiverClient)
	libHandler := library.NewHandler(libSvc, deps.Sanitizer, deps.Logger)
	libHandler.SetPhotoHost(deps.PhotoHost)

	bmSvc := bookmark.NewService(queries, func(tx pgx.Tx) bookmark.UserBookStore {
		return queries.WithTx(tx)
	}, deps.TxManager)
	bmHandler := bookmark.NewHandler(bmSvc, deps.Logger)

	return &Module{
		catalogHandler:  catHandler,
		libraryService:  libSvc,
		libraryHandler:  libHandler,
		bookmarkService: bmSvc,
		bookmarkHandler: bmHandler,
		public:          NewPublicBookReader(queries),
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup, verifier contracts.TokenVerifier) {
	booksGroup := v1.Group("/books")
	{
		booksGroup.GET("", m.catalogHandler.List)
		booksGroup.GET("/:slug", m.catalogHandler.Detail)
		booksGroup.POST("/bookmark", middleware.RequireAuth(verifier), m.bookmarkHandler.Toggle)
	}

	v1.GET("/users/:slug/books", m.libraryHandler.UserBooks)

	myBooksGroup := v1.Group("/my_books", middleware.RequireAuth(verifier))
	{
		myBooksGroup.POST("", m.libraryHandler.Add)
		myBooksGroup.PATCH("/:id", m.libraryHandler.Update)
		myBooksGroup.DELETE("/:id", m.libraryHandler.Delete)
	}
}

func (m *Module) PublicReader() contracts.BookReader {
	return m.public
}

func (m *Module) SetCollectionReader(cr contracts.CollectionReader) {
	m.catalogHandler.SetCollectionReader(cr)
}

func (m *Module) SetReviewStatsReader(rr contracts.ReviewStatsReader) {
	m.catalogHandler.SetReviewStatsReader(rr)
}

func (m *Module) SetShelfToggler(st contracts.ShelfToggler) {
	m.bookmarkService.SetShelfToggler(st)
}

func (m *Module) SetShelfBookRemover(sr contracts.ShelfBookRemover) {
	m.libraryService.SetShelfBookRemover(sr)
}
