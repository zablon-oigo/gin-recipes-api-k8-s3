package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"gin-recipes-api/models"
	"gin-recipes-api/repositories"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const (
	recipeListCacheKey = "recipes:list"
	cacheExpiration    = 5 * time.Minute
	requestTimeout     = 5 * time.Second
)

type RecipeHandler struct {
	repository *repositories.RecipeRepository
	redis      *redis.Client
}

func NewRecipeHandler(
	repository *repositories.RecipeRepository,
	redisClient *redis.Client,
) *RecipeHandler {
	return &RecipeHandler{
		repository: repository,
		redis:      redisClient,
	}
}

type ErrorResponse struct {
	Error string `json:"error"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

func (h *RecipeHandler) invalidateRecipeCache(ctx context.Context) {
	if err := h.redis.Del(ctx, recipeListCacheKey).Err(); err != nil {
		log.Printf("Failed to invalidate recipe cache: %v", err)
	}
}

func (h *RecipeHandler) CreateRecipe(c *gin.Context) {
	var recipe models.Recipe

	if err := c.ShouldBindJSON(&recipe); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	recipe.ID = bson.NilObjectID
	recipe.PublishedAt = time.Now()

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	if err := h.repository.Create(ctx, &recipe); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to create recipe",
		})
		return
	}

	h.invalidateRecipeCache(ctx)

	c.JSON(http.StatusCreated, recipe)
}

func (h *RecipeHandler) ListRecipes(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	cachedRecipes, err := h.redis.Get(ctx, recipeListCacheKey).Result()

	if err == nil {
		var recipes []models.Recipe

		if jsonErr := json.Unmarshal([]byte(cachedRecipes), &recipes); jsonErr == nil {
			c.Header("X-Cache", "HIT")
			c.JSON(http.StatusOK, recipes)
			return
		}

		log.Printf("Invalid recipe cache, refreshing: %v", &recipes)
		h.invalidateRecipeCache(ctx)

	} else if !errors.Is(err, redis.Nil) {
		log.Printf("Redis cache lookup failed: %v", err)
	}

	recipes, err := h.repository.FindAll(ctx)

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to retrieve recipes",
		})
		return
	}

	jsonData, err := json.Marshal(recipes)

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to serialize recipes",
		})
		return
	}

	if err := h.redis.Set(
		ctx,
		recipeListCacheKey,
		string(jsonData),
		cacheExpiration,
	).Err(); err != nil {
		log.Printf("Failed to cache recipes: %v", err)
	}

	c.Header("X-Cache", "MISS")
	c.JSON(http.StatusOK, recipes)
}

func (h *RecipeHandler) GetRecipe(c *gin.Context) {
	id, err := bson.ObjectIDFromHex(c.Param("id"))

	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid recipe ID",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	recipe, err := h.repository.FindByID(ctx, id)

	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: "Recipe not found",
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to retrieve recipe",
		})
		return
	}

	c.JSON(http.StatusOK, recipe)
}

func (h *RecipeHandler) UpdateRecipe(c *gin.Context) {
	id, err := bson.ObjectIDFromHex(c.Param("id"))

	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid recipe ID",
		})
		return
	}

	var recipe models.Recipe

	if err := c.ShouldBindJSON(&recipe); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: err.Error(),
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	err = h.repository.Update(ctx, id, &recipe)

	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: "Recipe not found",
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to update recipe",
		})
		return
	}

	h.invalidateRecipeCache(ctx)

	updatedRecipe, err := h.repository.FindByID(ctx, id)

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to retrieve updated recipe",
		})
		return
	}

	c.JSON(http.StatusOK, updatedRecipe)
}

func (h *RecipeHandler) DeleteRecipe(c *gin.Context) {
	id, err := bson.ObjectIDFromHex(c.Param("id"))

	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid recipe ID",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	err = h.repository.Delete(ctx, id)

	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: "Recipe not found",
		})
		return
	}

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to delete recipe",
		})
		return
	}

	h.invalidateRecipeCache(ctx)

	c.JSON(http.StatusOK, MessageResponse{
		Message: "Recipe has been deleted",
	})
}

func (h *RecipeHandler) SearchRecipes(c *gin.Context) {
	tag := c.Query("tag")

	if tag == "" {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Tag query parameter is required",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
	defer cancel()

	recipes, err := h.repository.SearchByTag(ctx, tag)

	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to search recipes",
		})
		return
	}

	c.JSON(http.StatusOK, recipes)
}
