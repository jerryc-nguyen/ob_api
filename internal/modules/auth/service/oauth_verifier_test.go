package service_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/modules/auth/service"
)

func TestHTTPOAuthVerifier_VerifyGoogleIDToken(t *testing.T) {
	t.Run("accepts valid id_token with matching aud and string email_verified=true", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, "valid-token", r.URL.Query().Get("id_token"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"sub": "google-123",
				"aud": "client-id-1",
				"email": "user@example.com",
				"email_verified": "true",
				"name": "Test User",
				"picture": "https://example.com/a.png"
			}`))
		}))
		defer srv.Close()

		v := service.NewHTTPOAuthVerifierWithOptions("client-id-1", srv.URL, srv.URL, srv.Client())
		info, err := v.Verify(context.Background(), "google_oauth2", "", "valid-token")
		require.NoError(t, err)
		require.Equal(t, "google_oauth2", info.Provider)
		require.Equal(t, "google-123", info.UID)
		require.Equal(t, "user@example.com", info.Email)
		require.Equal(t, "Test User", info.Name)
		require.Equal(t, "https://example.com/a.png", info.Avatar)
	})

	t.Run("rejects id_token when aud does not match GOOGLE_CLIENT_ID", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"sub": "google-123",
				"aud": "other-client-id",
				"email": "user@example.com",
				"email_verified": "true"
			}`))
		}))
		defer srv.Close()

		v := service.NewHTTPOAuthVerifierWithOptions("client-id-1", srv.URL, srv.URL, srv.Client())
		_, err := v.Verify(context.Background(), "google_oauth2", "", "wrong-aud-token")
		require.Error(t, err)
	})

	t.Run("rejects id_token when email is present but email_verified is false", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"sub": "google-123",
				"aud": "client-id-1",
				"email": "user@example.com",
				"email_verified": "false"
			}`))
		}))
		defer srv.Close()

		v := service.NewHTTPOAuthVerifierWithOptions("client-id-1", srv.URL, srv.URL, srv.Client())
		_, err := v.Verify(context.Background(), "google_oauth2", "", "unverified-email-token")
		require.Error(t, err)
	})
}

func TestHTTPOAuthVerifier_VerifyGoogleAccessToken(t *testing.T) {
	t.Run("accepts valid access_token with boolean email_verified=true", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, "Bearer access-123", r.Header.Get("Authorization"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"sub": "google-456",
				"email": "user2@example.com",
				"email_verified": true,
				"name": "User Two"
			}`))
		}))
		defer srv.Close()

		v := service.NewHTTPOAuthVerifierWithOptions("client-id-1", srv.URL, srv.URL, srv.Client())
		info, err := v.Verify(context.Background(), "google_oauth2", "access-123", "")
		require.NoError(t, err)
		require.Equal(t, "google-456", info.UID)
		require.Equal(t, "user2@example.com", info.Email)
	})
}
