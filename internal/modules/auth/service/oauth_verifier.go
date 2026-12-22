package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"ob_v2/api/internal/platform/apperr"
)

type OAuthUserInfo struct {
	Provider string
	UID      string
	Email    string
	Name     string
	Avatar   string
}

type OAuthVerifier interface {
	Verify(ctx context.Context, provider, accessToken, idToken string) (OAuthUserInfo, error)
}

type HTTPOAuthVerifier struct {
	client            *http.Client
	googleClientID    string
	googleTokenInfoEP string
	googleUserInfoEP  string
}

func NewHTTPOAuthVerifier(googleClientID string) *HTTPOAuthVerifier {
	return NewHTTPOAuthVerifierWithOptions(
		googleClientID,
		"https://oauth2.googleapis.com/tokeninfo",
		"https://www.googleapis.com/oauth2/v3/userinfo",
		&http.Client{Timeout: 10 * time.Second},
	)
}

func NewHTTPOAuthVerifierWithOptions(googleClientID, googleTokenInfoEP, googleUserInfoEP string, client *http.Client) *HTTPOAuthVerifier {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &HTTPOAuthVerifier{
		client:            client,
		googleClientID:    googleClientID,
		googleTokenInfoEP: googleTokenInfoEP,
		googleUserInfoEP:  googleUserInfoEP,
	}
}

func (v *HTTPOAuthVerifier) Verify(ctx context.Context, provider, accessToken, idToken string) (OAuthUserInfo, error) {
	switch provider {
	case "google_oauth2":
		return v.verifyGoogle(ctx, accessToken, idToken)
	case "facebook":
		return v.verifyFacebook(ctx, accessToken)
	default:
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", nil)
	}
}

func (v *HTTPOAuthVerifier) verifyGoogle(ctx context.Context, accessToken, idToken string) (OAuthUserInfo, error) {
	var endpoint string
	var useBearer bool
	var isIDToken bool

	switch {
	case idToken != "":
		endpoint = v.googleTokenInfoEP + "?id_token=" + url.QueryEscape(idToken)
		isIDToken = true
	case accessToken != "":
		endpoint = v.googleUserInfoEP
		useBearer = true
	default:
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", nil)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}
	if useBearer {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}

	resp, err := v.client.Do(req)
	if err != nil {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", fmt.Errorf("google status %d", resp.StatusCode))
	}

	var data struct {
		Sub           string          `json:"sub"`
		Aud           string          `json:"aud"`
		Email         string          `json:"email"`
		EmailVerified json.RawMessage `json:"email_verified"`
		Name          string          `json:"name"`
		Picture       string          `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.Sub == "" {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}

	if isIDToken && v.googleClientID != "" && data.Aud != v.googleClientID {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", fmt.Errorf("google aud mismatch"))
	}

	if data.Email != "" && !isTruthyJSONBool(data.EmailVerified) {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", fmt.Errorf("google email not verified"))
	}

	return OAuthUserInfo{
		Provider: "google_oauth2",
		UID:      data.Sub,
		Email:    data.Email,
		Name:     data.Name,
		Avatar:   data.Picture,
	}, nil
}

func isTruthyJSONBool(raw json.RawMessage) bool {
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s == "true"
	}
	return false
}

func (v *HTTPOAuthVerifier) verifyFacebook(ctx context.Context, accessToken string) (OAuthUserInfo, error) {
	if accessToken == "" {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", nil)
	}

	endpoint := "https://graph.facebook.com/me?fields=id,name,email,picture&access_token=" + url.QueryEscape(accessToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}

	resp, err := v.client.Do(req)
	if err != nil {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", fmt.Errorf("facebook status %d", resp.StatusCode))
	}

	var data struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Email   string `json:"email"`
		Picture struct {
			Data struct {
				URL string `json:"url"`
			} `json:"data"`
		} `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil || data.ID == "" {
		return OAuthUserInfo{}, apperr.Unauthorized("Xác thực OAuth không hợp lệ", err)
	}

	return OAuthUserInfo{
		Provider: "facebook",
		UID:      data.ID,
		Email:    data.Email,
		Name:     data.Name,
		Avatar:   data.Picture.Data.URL,
	}, nil
}
