package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"gin-recipes-api/auth"
	"gin-recipes-api/repositories"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	userRepository *repositories.UserRepository
}

func NewAuthHandler(repo *repositories.UserRepository) *AuthHandler {
	return &AuthHandler{
		userRepository: repo,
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
	Token   string `json:"token,omitempty"`
	User    any    `json:"user,omitempty"`
}

type ErrorResponse struct {
	Error string `json:"error"`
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
		User:    user,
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
		strings.TrimSpace(request.Email),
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

	c.JSON(http.StatusOK, AuthResponse{
		Message: "Login successful",
		Token:   token,
		User:    user,
	})
}
