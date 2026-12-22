package service

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ob_v2/api/internal/contracts"
)

type jwtClaims struct {
	UserID int64  `json:"user_id"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type JWTService struct {
	secret []byte
	ttl    time.Duration
}

func NewJWTService(secret string, ttl time.Duration) *JWTService {
	return &JWTService{
		secret: []byte(secret),
		ttl:    ttl,
	}
}

func (j *JWTService) Encode(userID int64, role string) (string, error) {
	now := time.Now()
	claims := jwtClaims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.ttl)),
		},
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(j.secret)
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}
	return signed, nil
}

func (j *JWTService) Verify(tokenStr string) (contracts.Actor, error) {
	if tokenStr == "" {
		return contracts.Actor{}, fmt.Errorf("empty token")
	}

	var claims jwtClaims
	tok, err := jwt.ParseWithClaims(
		tokenStr,
		&claims,
		func(t *jwt.Token) (any, error) {
			return j.secret, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !tok.Valid || claims.UserID <= 0 {
		return contracts.Actor{}, fmt.Errorf("invalid token: %w", err)
	}

	return contracts.Actor{
		UserID: claims.UserID,
		Role:   claims.Role,
	}, nil
}
