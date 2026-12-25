package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/config"
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth"
	"ob_v2/api/internal/modules/book_parsers"
	"ob_v2/api/internal/modules/books"
	"ob_v2/api/internal/modules/chat"
	"ob_v2/api/internal/modules/tags"
	"ob_v2/api/internal/modules/comments"
	"ob_v2/api/internal/modules/photos"
	"ob_v2/api/internal/modules/reviews"
	"ob_v2/api/internal/modules/search"
	"ob_v2/api/internal/modules/uploads"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/middleware"
	"ob_v2/api/internal/platform/queue"
	"ob_v2/api/internal/platform/sanitizer"
	"ob_v2/api/pkg/devlog"
)

func NewRouter(cfg config.Config, pool *pgxpool.Pool, log *slog.Logger) (*gin.Engine, error) {
	return NewRouterWithDevLog(cfg, pool, log, nil)
}

func NewRouterWithDevLog(cfg config.Config, pool *pgxpool.Pool, log *slog.Logger, dl *devlog.Logger) (*gin.Engine, error) {
	r, _, err := NewRouterWithChat(context.Background(), cfg, pool, log, dl)
	return r, err
}

func NewRouterWithChat(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, log *slog.Logger, dl *devlog.Logger) (*gin.Engine, func(), error) {
	riverClient, err := queue.NewInsertOnlyClient(pool)
	if err != nil {
		return nil, nil, err
	}

	if cfg.AppEnv == "production" || cfg.AppEnv == "staging" {
		gin.SetMode(gin.ReleaseMode)
	}

	txMgr := db.NewTxManager(pool)
	san := sanitizer.New()
	avatarPresenter := mediakit.NewAvatarPresenter(cfg.PhotoHost, mediakit.DefaultAvatars{
		FB: cfg.DefaultAvatars.FB,
		GG: cfg.DefaultAvatars.GG,
	})
	photosMod := photos.New(photos.Deps{Pool: pool})
	uploadsMod := uploads.New(uploads.Deps{
		Pool:   pool,
		Config: cfg,
		Logger: log,
	})
	authMod := auth.New(auth.Deps{
		Pool:            pool,
		TxManager:       txMgr,
		RiverClient:     riverClient,
		JWTSecret:       cfg.JWTSecret,
		JWTTTL:          cfg.JWTTTL,
		GoogleClientID:  cfg.GoogleClientID,
		AppEnv:          cfg.AppEnv,
		PhotoHost:       cfg.PhotoHost,
		AvatarPresenter: avatarPresenter,
		Logger:          log,
	})
	booksMod := books.New(books.Deps{
		Pool:        pool,
		TxManager:   txMgr,
		RiverClient: riverClient,
		UserReader:  authMod.PublicReader(),
		PhotoReader: photosMod.PublicReader(),
		PhotoHost:   cfg.PhotoHost,
		Sanitizer:   san,
		Logger:      log,
	})
	tagsMod := tags.New(tags.Deps{
		Pool:        pool,
		TxManager:   txMgr,
		RiverClient: riverClient,
		UserReader:  authMod.PublicReader(),
		BookReader:  booksMod.PublicReader(),
		PhotoHost:   cfg.PhotoHost,
		Logger:      log,
	})
	booksMod.SetCollectionReader(tagsMod.PublicReader())
	booksMod.SetShelfToggler(tagsMod.PublicShelfToggler())
	booksMod.SetShelfBookRemover(tagsMod.PublicShelfBookRemover())

	reviewsMod := reviews.New(reviews.Deps{
		Pool:             pool,
		TxManager:        txMgr,
		RiverClient:      riverClient,
		UserReader:       authMod.PublicReader(),
		BookReader:       booksMod.PublicReader(),
		CollectionReader: tagsMod.PublicReader(),
		PhotoReader:      photosMod.PublicReader(),
		UploadTracker:    uploadsMod.PublicTracker(),
		PhotoHost:        cfg.PhotoHost,
		Sanitizer:        san,
		Logger:           log,
	})
	booksMod.SetReviewStatsReader(reviewsMod.PublicStatsReader())

	commentsMod := comments.New(comments.Deps{
		Pool:       pool,
		TxManager:  txMgr,
		UserReader: authMod.PublicMentionReader(),
		TargetHooks: map[string]contracts.CommentTargetHook{
			"Post": reviewsMod.CommentTargetHook(),
		},
		PhotoHost: cfg.PhotoHost,
		Logger:    log,
	})

	searchMod := search.New(search.Deps{
		Pool:       pool,
		BookReader: booksMod.PublicReader(),
		UserReader: authMod.PublicReader(),
		PhotoHost:  cfg.PhotoHost,
		Logger:     log,
	})

	chatMod := chat.New(chat.Deps{
		Pool:            pool,
		TxManager:       txMgr,
		UserReader:      authMod.PublicReader(),
		PhotoHost:       cfg.PhotoHost,
		AvatarPresenter: avatarPresenter,
		Sanitizer:       san,
		Logger:          log,
	})
	chatMod.Start(ctx)

	r := gin.New()
	reqLogger := middleware.SlogLogger(log)
	if dl != nil {
		reqLogger = dl.GinMiddleware()
	}
	r.Use(
		middleware.RequestID(),
		middleware.Recovery(log),
		reqLogger,
		middleware.CORS(cfg.AllowedOrigins),
	)

	r.GET("/up", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	r.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	authMod.RegisterRoutes(v1)
	booksMod.RegisterRoutes(v1, authMod.TokenVerifier())
	bookParsersMod := book_parsers.New(book_parsers.Deps{
		Sanitizer: san,
		Logger:    log,
	})
	bookParsersMod.RegisterRoutes(v1, authMod.TokenVerifier())
	tagsMod.RegisterRoutes(v1, authMod.TokenVerifier())
	reviewsMod.RegisterRoutes(v1, authMod.TokenVerifier())
	uploadsMod.RegisterRoutes(v1, authMod.TokenVerifier())
	commentsMod.RegisterRoutes(v1, authMod.TokenVerifier())
	searchMod.RegisterRoutes(v1)
	chatMod.RegisterRoutes(v1, authMod.TokenVerifier())

	return r, chatMod.Close, nil
}

func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}
