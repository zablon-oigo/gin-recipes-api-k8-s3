package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"gin-recipes-api/auth"
	"gin-recipes-api/repositories"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

type AuthHandler struct {
	userRepository *repositories.UserRepository
	redisClient    *redis.Client
}

func NewAuthHandler(
	repo *repositories.UserRepository,
	redisClient *redis.Client,
) *AuthHandler {
	return &AuthHandler{
		userRepository: repo,
		redisClient:    redisClient,
	}
}

type RegisterRequest struct {
	Username string `json:"username" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type AuthResponse struct {
	Message string `json:"message,omitempty"`
	User    any    `json:"user,omitempty"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var request RegisterRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid registration details",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	user, err := auth.Register(
		ctx,
		h.userRepository,
		request.Username,
		request.Email,
		request.Password,
	)

	if errors.Is(err, auth.ErrEmailExists) {
		c.JSON(http.StatusConflict, ErrorResponse{
			Error: "Email is already registered",
		})
		return
	}

	if errors.Is(err, auth.ErrPasswordTooShort) ||
		errors.Is(err, auth.ErrInvalidInput) {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to register user",
		})
		return
	}

	c.JSON(http.StatusCreated, AuthResponse{
		Message: "User registered successfully",
		User: gin.H{
			"id":       user.ID.Hex(),
			"username": user.Username,
			"email":    user.Email,
			"role":     user.Role,
		},
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var request LoginRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Email and password are required",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	token, user, err := auth.Login(
		ctx,
		h.userRepository,
		h.redisClient,
		request.Email,
		request.Password,
	)

	if errors.Is(err, auth.ErrInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, ErrorResponse{
			Error: "Invalid email or password",
		})
		return
	}

	if errors.Is(err, auth.ErrJWTSecretMissing) {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Authentication service is not configured",
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Login failed",
		})
		return
	}

	// Store JWT in an HttpOnly cookie
	c.SetSameSite(http.SameSiteLaxMode)

	c.SetCookie(
		"access_token",
		token,
		int(auth.TokenExpiration.Seconds()),
		"/",
		"",
		false, // true in HTTPS production
		true,  // HttpOnly
	)

	c.JSON(http.StatusOK, AuthResponse{
		Message: "Login successful",
		User: gin.H{
			"id":       user.ID.Hex(),
			"username": user.Username,
			"email":    user.Email,
			"role":     user.Role,
		},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	sessionValue, exists := c.Get("sessionID")

	if !exists {
		c.JSON(http.StatusUnauthorized, ErrorResponse{
			Error: "No active session",
		})
		return
	}

	sessionID, ok := sessionValue.(string)
	if !ok || sessionID == "" {
		c.JSON(http.StatusUnauthorized, ErrorResponse{
			Error: "Invalid session",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	if err := auth.Logout(ctx, h.redisClient, sessionID); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to terminate session",
		})
		return
	}

	// Clear the browser cookie
	c.SetSameSite(http.SameSiteLaxMode)

	c.SetCookie(
		"access_token",
		"",
		-1,
		"/",
		"",
		false,
		true,
	)

	c.JSON(http.StatusOK, AuthResponse{
		Message: "Logout successful",
	})
}
