package auth

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/handler"
	"ob_v2/api/internal/modules/auth/service"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/mediakit"
)

type Deps struct {
	Pool            *pgxpool.Pool
	TxManager       db.TxManager
	RiverClient     *river.Client[pgx.Tx]
	JWTSecret       string
	JWTTTL          time.Duration
	GoogleClientID  string
	AppEnv          string
	PhotoHost       string
	AvatarPresenter *mediakit.AvatarPresenter
	Logger          *slog.Logger
}

type Module struct {
	handler  *handler.AuthHandler
	jwtSvc   *service.JWTService
	public   *PublicUserReader
	appEnv   string
}

func New(deps Deps) *Module {
	queries := gen.New(deps.Pool)
	withTx := func(tx pgx.Tx) gen.Querier {
		return queries.WithTx(tx)
	}

	jwtSvc := service.NewJWTService(deps.JWTSecret, deps.JWTTTL)
	verifier := service.NewHTTPOAuthVerifier(deps.GoogleClientID)
	svc := service.New(queries, withTx, deps.TxManager, jwtSvc, verifier, deps.AppEnv)
	svc.SetRiverClient(deps.RiverClient)

	avatarPresenter := deps.AvatarPresenter
	if avatarPresenter == nil {
		avatarPresenter = mediakit.NewAvatarPresenter(deps.PhotoHost, mediakit.DefaultAvatars{})
	}

	ah := handler.NewAuthHandler(svc, deps.Logger)
	ah.SetPhotoHost(deps.PhotoHost)
	ah.SetAvatarPresenter(avatarPresenter)

	pub := NewPublicUserReader(queries)
	pub.SetPhotoHost(deps.PhotoHost)
	pub.SetAvatarPresenter(avatarPresenter)

	return &Module{
		handler: ah,
		jwtSvc:  jwtSvc,
		public:  pub,
		appEnv:  deps.AppEnv,
	}
}

func (m *Module) RegisterRoutes(v1 *gin.RouterGroup) {
	handler.RegisterRoutes(v1, m.handler, m.jwtSvc, m.appEnv)
}

func (m *Module) PublicReader() contracts.UserReader {
	return m.public
}

func (m *Module) PublicMentionReader() contracts.UserMentionReader {
	return m.public
}

func (m *Module) TokenVerifier() contracts.TokenVerifier {
	return m.jwtSvc
}
