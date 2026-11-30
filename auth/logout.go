package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/redis/go-redis/v9"
)

var ErrInvalidSession = errors.New("invalid session")

func Logout(
	ctx context.Context,
	redisClient *redis.Client,
	sessionID string,
) error {

	sessionID = strings.TrimSpace(sessionID)

	if sessionID == "" {
		return ErrInvalidSession
	}

	// Revoke session in redis
	key := "session:" + sessionID

	if err := redisClient.Del(ctx, key).Err(); err != nil {
		return err
	}

	return nil
}
