package auth

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"gin-recipes-api/models"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrEmailExists      = errors.New("email already registered")
	ErrInvalidInput     = errors.New("invalid registration details")
	ErrPasswordTooShort = errors.New("password must contain at least 8 characters")
)

type UserRepository interface {
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
}

func Register(
	ctx context.Context,
	repo UserRepository,
	username string,
	email string,
	password string,
) (*models.User, error) {

	username = strings.TrimSpace(username)
	email = strings.ToLower(strings.TrimSpace(email))

	if username == "" || email == "" || password == "" {
		return nil, ErrInvalidInput
	}

	if _, err := mail.ParseAddress(email); err != nil {
		return nil, ErrInvalidInput
	}

	if len(password) < 8 {
		return nil, ErrPasswordTooShort
	}

	_, err := repo.FindByEmail(ctx, email)

	if err == nil {
		return nil, ErrEmailExists
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return nil, err
	}

	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	user := &models.User{
		Username:  username,
		Email:     email,
		Password:  string(hashedPassword),
		Role:      "user",
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := repo.Create(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrEmailExists
		}
		return nil, err
	}

	return user, nil
}
