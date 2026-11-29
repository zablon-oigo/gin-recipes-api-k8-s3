package auth

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"gin-recipes-api/models"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrJWTSecretMissing   = errors.New("JWT_SECRET is not configured")
)

const TokenExpiration = 24 * time.Hour

type Claims struct {
	UserID string `json:"userId"`
	Email  string `json:"email"`
	Role   string `json:"role"`

	jwt.RegisteredClaims
}

func Login(
	ctx context.Context,
	repo UserRepository,
	email string,
	password string,
) (string, *models.User, error) {

	_ = ctx

	email = strings.ToLower(strings.TrimSpace(email))

	user, err := repo.FindByEmail(context.Background(), email)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	err = bcrypt.CompareHashAndPassword(
		[]byte(user.Password),
		[]byte(password),
	)

	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return "", nil, ErrJWTSecretMissing
	}

	now := time.Now()

	claims := Claims{
		UserID: user.ID.Hex(),
		Email:  user.Email,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:  user.ID.Hex(),
			IssuedAt: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(
				now.Add(TokenExpiration),
			),
			Issuer: "recipes-api",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	signedToken, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", nil, err
	}

	return signedToken, user, nil
}
