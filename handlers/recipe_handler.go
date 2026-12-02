package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"gin-recipes-api/models"
	"gin-recipes-api/repositories"

	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"gin-recipes-api/storage"
)

const (
	recipeListCacheKey = "recipes:list"
	cacheExpiration    = 5 * time.Minute
	requestTimeout     = 5 * time.Second
	maxImageSize       = 5 << 20 // 5 MB
)

type RecipeHandler struct {
	repository  *repositories.RecipeRepository
	redis       *redis.Client
	objectStore *storage.SeaweedFS
}

func NewRecipeHandler(
	repository *repositories.RecipeRepository,
	redisClient *redis.Client,
	objectStore *storage.SeaweedFS,
) *RecipeHandler {
	return &RecipeHandler{
		repository:  repository,
		redis:       redisClient,
		objectStore: objectStore,
	}
}

func (h *RecipeHandler) invalidateRecipeCache(ctx context.Context) {
	if err := h.redis.Del(ctx, recipeListCacheKey).Err(); err != nil {
		log.Printf("Failed to invalidate recipe cache: %v", err)
	}
}

func (h *RecipeHandler) CreateRecipe(c *gin.Context) {
	// Limit request size
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxImageSize+(1<<20),
	)

	// Parse multipart form
	if err := c.Request.ParseMultipartForm(maxImageSize + (1 << 20)); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid multipart form",
		})
		return
	}

	// Recipe fields come as a JSON string
	recipeJSON := c.PostForm("recipe")
	if recipeJSON == "" {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Recipe data is required",
		})
		return
	}

	var recipe models.Recipe
	if err := json.Unmarshal([]byte(recipeJSON), &recipe); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid recipe JSON",
		})
		return
	}

	now := time.Now().UTC()
	recipe.ID = bson.NilObjectID
	recipe.PublishedAt = now
	recipe.CreatedAt = now
	recipe.UpdatedAt = now

	// Optional image upload
	file, header, err := c.Request.FormFile("image")
	if err == nil {
		defer file.Close()

		if header.Size > maxImageSize {
			c.JSON(http.StatusRequestEntityTooLarge, ErrorResponse{
				Error: "Image must not exceed 5 MB",
			})
			return
		}

		// Detect content type
		buffer := make([]byte, 512)
		n, readErr := file.Read(buffer)
		if readErr != nil && readErr != io.EOF {
			c.JSON(http.StatusBadRequest, ErrorResponse{
				Error: "Unable to read image",
			})
			return
		}

		contentType := http.DetectContentType(buffer[:n])
		extensions := map[string]string{
			"image/jpeg": ".jpg",
			"image/png":  ".png",
			"image/webp": ".webp",
		}

		extension, allowed := extensions[contentType]
		if !allowed {
			c.JSON(http.StatusBadRequest, ErrorResponse{
				Error: "Only JPEG, PNG and WebP images are supported",
			})
			return
		}

		// Generate key
		randomBytes := make([]byte, 16)
		if _, err := rand.Read(randomBytes); err != nil {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: "Failed to generate image identifier",
			})
			return
		}

		imageID := hex.EncodeToString(randomBytes)
		objectKey := "recipes/" + imageID + extension

		// Reset file reader
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: "Unable to process image",
			})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
		defer cancel()

		if err := h.objectStore.Upload(ctx, objectKey, file, contentType); err != nil {
			log.Printf("Image upload failed: %v", err)
			c.JSON(http.StatusInternalServerError, ErrorResponse{
				Error: "Failed to upload image",
			})
			return
		}

		scheme := "https"
		if c.Request.TLS == nil {
			scheme = "http"
		}

		recipe.ImageURL = fmt.Sprintf(
			"%s://%s/api/v1/recipe-images/%s",
			scheme,
			c.Request.Host,
			imageID+extension,
		)
		recipe.ImageKey = objectKey
	}

	// Save recipe (with or without image)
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

// func (h *RecipeHandler) CreateRecipe(c *gin.Context) {
// 	var recipe models.Recipe

// 	if err := c.ShouldBindJSON(&recipe); err != nil {
// 		c.JSON(http.StatusBadRequest, ErrorResponse{
// 			Error: err.Error(),
// 		})
// 		return
// 	}

// 	now := time.Now().UTC()

// 	recipe.ID = bson.NilObjectID
// 	recipe.PublishedAt = now
// 	recipe.CreatedAt = now
// 	recipe.UpdatedAt = now

// 	ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
// 	defer cancel()

// 	if err := h.repository.Create(ctx, &recipe); err != nil {
// 		c.JSON(http.StatusInternalServerError, ErrorResponse{
// 			Error: "Failed to create recipe",
// 		})
// 		return
// 	}

// 	h.invalidateRecipeCache(ctx)

// 	c.JSON(http.StatusCreated, recipe)
// }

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

	// Load the recipe first so we know the image key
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

	// Delete from MongoDB
	if err := h.repository.Delete(ctx, id); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to delete recipe",
		})
		return
	}

	// Delete image from SeaweedFS if one exists
	if recipe.ImageKey != "" {
		if delErr := h.objectStore.Delete(ctx, recipe.ImageKey); delErr != nil {
			log.Printf("Failed to delete image %s: %v", recipe.ImageKey, delErr)
		}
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

func (h *RecipeHandler) UploadRecipeImage(c *gin.Context) {

	// Limit the total multipart request size
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxImageSize+(1<<20),
	)

	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Image file is required",
		})
		return
	}
	defer file.Close()

	// Check image size
	if header.Size > maxImageSize {
		c.JSON(http.StatusRequestEntityTooLarge, ErrorResponse{
			Error: "Image must not exceed 5 MB",
		})
		return
	}

	// Read the first 512 bytes to detect actual content type
	buffer := make([]byte, 512)

	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Unable to read image",
		})
		return
	}

	contentType := http.DetectContentType(buffer[:n])

	// Only allow supported image formats
	extensions := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}

	extension, allowed := extensions[contentType]
	if !allowed {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Only JPEG, PNG and WebP images are supported",
		})
		return
	}

	// Generate a random object key
	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to generate image identifier",
		})
		return
	}

	imageID := hex.EncodeToString(randomBytes)
	objectKey := "recipes/" + imageID + extension

	// Reset file position after content detection
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Unable to process image",
		})
		return
	}

	ctx, cancel := context.WithTimeout(
		c.Request.Context(),
		30*time.Second,
	)
	defer cancel()

	// Upload image to SeaweedFS
	err = h.objectStore.Upload(
		ctx,
		objectKey,
		file,
		contentType,
	)

	if err != nil {
		log.Printf("Image upload failed: %v", err)

		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to upload image",
		})
		return
	}

	// Construct an HTTPS URL for the API image endpoint
	scheme := "https"
	if c.Request.TLS == nil {
		scheme = "http"
	}

	imageURL := fmt.Sprintf(
		"%s://%s/api/v1/recipe-images/%s",
		scheme,
		c.Request.Host,
		imageID+extension,
	)

	c.JSON(http.StatusCreated, gin.H{
		"message":  "Image uploaded successfully",
		"imageURL": imageURL,
		"imageKey": objectKey,
	})
}

func (h *RecipeHandler) GetRecipeImage(c *gin.Context) {

	filename := c.Param("filename")

	// Only accept a generated filename, not a path.
	if filename == "" || filepath.Base(filename) != filename {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid image identifier",
		})
		return
	}

	extension := strings.ToLower(filepath.Ext(filename))

	if extension != ".jpg" &&
		extension != ".png" &&
		extension != ".webp" {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Unsupported image format",
		})
		return
	}

	objectKey := "recipes/" + filename

	ctx, cancel := context.WithTimeout(
		c.Request.Context(),
		30*time.Second,
	)
	defer cancel()

	body, contentType, err := h.objectStore.Download(
		ctx,
		objectKey,
	)

	if err != nil {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: "Image not found",
		})
		return
	}
	defer body.Close()

	if contentType != "image/jpeg" &&
		contentType != "image/png" &&
		contentType != "image/webp" {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Invalid stored image type",
		})
		return
	}

	c.Header("Content-Type", contentType)
	c.Header("Cache-Control", "public, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")

	c.Status(http.StatusOK)

	if _, err := io.Copy(c.Writer, body); err != nil {
		log.Printf("Failed to stream recipe image: %v", err)
	}
}

func (h *RecipeHandler) UpdateRecipeImage(c *gin.Context) {
	id, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Invalid recipe ID",
		})
		return
	}

	// Limit size
	c.Request.Body = http.MaxBytesReader(
		c.Writer,
		c.Request.Body,
		maxImageSize+(1<<20),
	)

	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Image file is required",
		})
		return
	}
	defer file.Close()

	if header.Size > maxImageSize {
		c.JSON(http.StatusRequestEntityTooLarge, ErrorResponse{
			Error: "Image must not exceed 5 MB",
		})
		return
	}

	// Detect content type
	buffer := make([]byte, 512)
	n, readErr := file.Read(buffer)
	if readErr != nil && readErr != io.EOF {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Unable to read image",
		})
		return
	}

	contentType := http.DetectContentType(buffer[:n])
	extensions := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}

	extension, allowed := extensions[contentType]
	if !allowed {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "Only JPEG, PNG and WebP images are supported",
		})
		return
	}

	// Generate new key
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to generate image identifier",
		})
		return
	}

	imageID := hex.EncodeToString(randomBytes)
	objectKey := "recipes/" + imageID + extension

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Unable to process image",
		})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()

	// Upload new image
	if err := h.objectStore.Upload(ctx, objectKey, file, contentType); err != nil {
		log.Printf("Image upload failed: %v", err)
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to upload image",
		})
		return
	}

	scheme := "https"
	if c.Request.TLS == nil {
		scheme = "http"
	}

	imageURL := fmt.Sprintf(
		"%s://%s/api/v1/recipe-images/%s",
		scheme,
		c.Request.Host,
		imageID+extension,
	)

	// Load existing recipe so we can optionally delete the old object
	existing, err := h.repository.FindByID(ctx, id)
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

	if existing.ImageKey != "" && existing.ImageKey != objectKey {
		if delErr := h.objectStore.Delete(ctx, existing.ImageKey); delErr != nil {
			log.Printf("Failed to delete old image %s: %v", existing.ImageKey, delErr)
		}
	}

	// Update only the image fields
	existing.ImageURL = imageURL
	existing.ImageKey = objectKey
	existing.UpdatedAt = time.Now().UTC()

	if err := h.repository.Update(ctx, id, existing); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: "Failed to update recipe image",
		})
		return
	}

	h.invalidateRecipeCache(ctx)

	c.JSON(http.StatusOK, gin.H{
		"message":  "Recipe image updated",
		"imageURL": imageURL,
		"imageKey": objectKey,
	})
}
