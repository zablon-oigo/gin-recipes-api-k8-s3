package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"time"

	"gin-recipes-api/models"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrJWTSecretMissing   = errors.New("JWT_SECRET is not configured")
)

const (
	TokenExpiration = 24 * time.Hour
	JWTIssuer       = "recipes-api"
)

type Claims struct {
	UserID string `json:"userId"`
	Email  string `json:"email"`
	Role   string `json:"role"`

	jwt.RegisteredClaims
}

func Login(
	ctx context.Context,
	repo UserRepository,
	redisClient *redis.Client,
	email string,
	password string,
) (string, *models.User, error) {

	// Normalize email
	email = strings.ToLower(strings.TrimSpace(email))

	// Find user
	user, err := repo.FindByEmail(ctx, email)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Verify password
	err = bcrypt.CompareHashAndPassword(
		[]byte(user.Password),
		[]byte(password),
	)

	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Get JWT secret
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < 32 {
		return "", nil, ErrJWTSecretMissing
	}

	// Generate a cryptographically secure session ID
	sessionBytes := make([]byte, 32)

	if _, err := rand.Read(sessionBytes); err != nil {
		return "", nil, err
	}

	sessionID := hex.EncodeToString(sessionBytes)

	// Create JWT claims
	now := time.Now()

	claims := Claims{
		UserID: user.ID.Hex(),
		Email:  user.Email,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        sessionID,
			Subject:   user.ID.Hex(),
			Issuer:    JWTIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(TokenExpiration)),
		},
	}

	// Create JWT
	token := jwt.NewWithClaims(
		jwt.SigningMethodHS256,
		claims,
	)

	signedToken, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", nil, err
	}

	// Store active session in redis
	sessionKey := "session:" + sessionID

	err = redisClient.Set(
		ctx,
		sessionKey,
		user.ID.Hex(),
		TokenExpiration,
	).Err()

	if err != nil {
		return "", nil, err
	}

	return signedToken, user, nil
}
