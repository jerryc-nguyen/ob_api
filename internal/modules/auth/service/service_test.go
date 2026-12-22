package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/service"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type fakeTxManager struct{}

func (f fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeOAuthVerifier struct {
	user *service.OAuthUserInfo
	err  error
}

func (f fakeOAuthVerifier) Verify(ctx context.Context, provider, accessToken, idToken string) (service.OAuthUserInfo, error) {
	if f.err != nil {
		return service.OAuthUserInfo{}, f.err
	}
	return *f.user, nil
}

type memQuerier struct {
	nextUserID int64
	nextOAID   int64
	users      map[int64]gen.User
	oauths     map[string]gen.OauthAccount
}

func newMemQuerier() *memQuerier {
	return &memQuerier{
		nextUserID: 1,
		nextOAID:   1,
		users:      make(map[int64]gen.User),
		oauths:     make(map[string]gen.OauthAccount),
	}
}

func (m *memQuerier) WithTx(tx pgx.Tx) gen.Querier { return m }

func (m *memQuerier) GetUserByID(ctx context.Context, id int64) (gen.User, error) {
	u, ok := m.users[id]
	if !ok {
		return gen.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (m *memQuerier) GetUsersByIDs(ctx context.Context, ids []int64) ([]gen.User, error) {
	var out []gen.User
	for _, id := range ids {
		if u, ok := m.users[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

func (m *memQuerier) GetUserBySlug(ctx context.Context, slug string) (gen.User, error) {
	for _, u := range m.users {
		if u.Slug == slug {
			return u, nil
		}
	}
	return gen.User{}, pgx.ErrNoRows
}

func (m *memQuerier) GetUserByLowerEmail(ctx context.Context, email string) (gen.User, error) {
	if email == "" {
		return gen.User{}, pgx.ErrNoRows
	}
	for _, u := range m.users {
		if u.Email != "" && equalFold(u.Email, email) {
			return u, nil
		}
	}
	return gen.User{}, pgx.ErrNoRows
}

func (m *memQuerier) CreateUser(ctx context.Context, arg gen.CreateUserParams) (gen.User, error) {
	id := m.nextUserID
	m.nextUserID++
	u := gen.User{
		ID:        id,
		Email:     arg.Email,
		Name:      arg.Name,
		Slug:      arg.Slug,
		AvatarUrl: arg.AvatarUrl,
		Role:      arg.Role,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	m.users[id] = u
	return u, nil
}

func (m *memQuerier) TouchUserSignIn(ctx context.Context, id int64) (gen.User, error) {
	u, ok := m.users[id]
	if !ok {
		return gen.User{}, pgx.ErrNoRows
	}
	u.SignInCount++
	u.LastSignInAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	m.users[id] = u
	return u, nil
}

func (m *memQuerier) GetUsersBySlugs(ctx context.Context, slugs []string) ([]gen.User, error) {
	return nil, nil
}

func (m *memQuerier) SearchUsersByQuery(ctx context.Context, arg gen.SearchUsersByQueryParams) ([]gen.User, error) {
	return nil, nil
}

func (m *memQuerier) GetOAuthAccountByProviderUID(ctx context.Context, arg gen.GetOAuthAccountByProviderUIDParams) (gen.OauthAccount, error) {
	oa, ok := m.oauths[arg.Provider+":"+arg.Uid]
	if !ok {
		return gen.OauthAccount{}, pgx.ErrNoRows
	}
	return oa, nil
}

func (m *memQuerier) CreateOAuthAccount(ctx context.Context, arg gen.CreateOAuthAccountParams) (gen.OauthAccount, error) {
	id := m.nextOAID
	m.nextOAID++
	oa := gen.OauthAccount{
		ID:          id,
		UserID:      arg.UserID,
		Provider:    arg.Provider,
		Uid:         arg.Uid,
		Email:       arg.Email,
		OauthName:   arg.OauthName,
		OauthAvatar: arg.OauthAvatar,
	}
	m.oauths[arg.Provider+":"+arg.Uid] = oa
	return oa, nil
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func TestJWTService_EncodeVerify_RejectsWrongAlg(t *testing.T) {
	j := service.NewJWTService("my-secret", 24*time.Hour)

	tok, err := j.Encode(123, "admin")
	require.NoError(t, err)

	actor, err := j.Verify(tok)
	require.NoError(t, err)
	require.Equal(t, int64(123), actor.UserID)
	require.Equal(t, "admin", actor.Role)

	// alg: none must be rejected
	noneTok := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"user_id": 123,
		"exp":     time.Now().Add(time.Hour).Unix(),
	})
	signedNone, err := noneTok.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	_, err = j.Verify(signedNone)
	require.Error(t, err)
}

func TestOAuthLogin_NewUser_LinksOAuthAndTouchesSignIn(t *testing.T) {
	q := newMemQuerier()
	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{
		user: &service.OAuthUserInfo{
			Provider: "google_oauth2",
			UID:      "g-1",
			Email:    "Reader@Example.com",
			Name:     "Reader",
			Avatar:   "https://img/a.png",
		},
	}, "development")

	res, err := svc.OAuthLogin(context.Background(), service.OAuthLoginInput{
		Provider: "google_oauth2",
		IDToken:  "id-tok",
	})
	require.NoError(t, err)
	require.NotEmpty(t, res.Token)
	require.Equal(t, "reader@example.com", res.User.Email)
	require.Equal(t, int32(1), res.User.SignInCount)
	require.Len(t, q.oauths, 1)
}

func TestOAuthLogin_ExistingEmail_LinksNewOAuthWithoutDuplicateUser(t *testing.T) {
	q := newMemQuerier()
	existing, _ := q.CreateUser(context.Background(), gen.CreateUserParams{
		Email: "same@example.com",
		Name:  "Same User",
		Slug:  "same-user-111",
		Role:  "owner",
	})

	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{
		user: &service.OAuthUserInfo{
			Provider: "facebook",
			UID:      "fb-99",
			Email:    "SAME@example.com",
			Name:     "Same User FB",
		},
	}, "development")

	res, err := svc.OAuthLogin(context.Background(), service.OAuthLoginInput{
		Provider:    "facebook",
		AccessToken: "fb-tok",
	})
	require.NoError(t, err)
	require.Equal(t, existing.ID, res.User.ID)
	require.Len(t, q.users, 1)
	require.Len(t, q.oauths, 1)
}

func TestOAuthLogin_InvalidToken_ReturnsUnauthorized(t *testing.T) {
	q := newMemQuerier()
	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{
		err: apperr.Unauthorized("Xác thực OAuth không hợp lệ", nil),
	}, "development")

	_, err := svc.OAuthLogin(context.Background(), service.OAuthLoginInput{Provider: "google_oauth2"})
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindUnauthorized, appErr.Kind)
}

func TestDevLogin_NonDevEnv_ReturnsForbidden(t *testing.T) {
	q := newMemQuerier()
	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{}, "production")

	_, err := svc.DevLogin(context.Background(), service.DevLoginInput{Email: "a@b.com"})
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindForbidden, appErr.Kind)
}

func TestDevLogin_EmptyEmail_ReturnsValidation(t *testing.T) {
	q := newMemQuerier()
	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{}, "development")

	_, err := svc.DevLogin(context.Background(), service.DevLoginInput{Email: "   "})
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindValidation, appErr.Kind)
}

func TestProfile_NotFoundUser_ReturnsUnauthorized(t *testing.T) {
	q := newMemQuerier()
	jwtSvc := service.NewJWTService("secret", time.Hour)
	svc := service.New(q, func(tx pgx.Tx) gen.Querier { return q }, fakeTxManager{}, jwtSvc, fakeOAuthVerifier{}, "development")

	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 999, Role: "owner"})
	_, err := svc.Profile(ctx)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindUnauthorized, appErr.Kind)
}
