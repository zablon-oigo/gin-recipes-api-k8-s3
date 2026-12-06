package routes

import (
	"gin-recipes-api/handlers"
	"gin-recipes-api/middleware"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

func SetupRoutes(
	recipeHandler *handlers.RecipeHandler,
	authHandler *handlers.AuthHandler,
	redisClient *redis.Client,
) *gin.Engine {

	router := gin.Default()

	api := router.Group("/api/v1")
	api.GET("/prometheus", gin.WrapH(promhttp.Handler()))
	api.GET("/recipe-images/:filename", recipeHandler.GetRecipeImage)
	api.GET("/preomtheus", gin.WrapH(promhttp.Handler()))
	{
		// Authentication routes
		authRoutes := api.Group("/auth")
		{
			authRoutes.POST("/register", authHandler.Register)
			authRoutes.POST("/login", authHandler.Login)

			protectedAuth := authRoutes.Group("")
			protectedAuth.Use(middleware.JWTAuth(redisClient))
			{
				protectedAuth.POST("/logout", authHandler.Logout)
			}
		}

		// Public recipe routes
		recipes := api.Group("/recipes")
		{
			recipes.GET("", recipeHandler.ListRecipes)
			recipes.GET("/search", recipeHandler.SearchRecipes)
			recipes.GET("/:id", recipeHandler.GetRecipe)
		}

		// Protected recipe routes
		// protected := recipes.Group("")
		// protected.Use(middleware.APIKeyAuth())
		protectedRecipes := api.Group("/recipes")
		protectedRecipes.Use(middleware.JWTAuth(redisClient))
		{
			// protectedRecipes.GET("/search", recipeHandler.SearchRecipes)
			protectedRecipes.POST("", recipeHandler.CreateRecipe)
			protectedRecipes.PUT("/:id", recipeHandler.UpdateRecipe)
			protectedRecipes.PUT("/:id/image", recipeHandler.UpdateRecipeImage)
			protectedRecipes.DELETE("/:id", recipeHandler.DeleteRecipe)
			protectedRecipes.POST("/upload-image", recipeHandler.UploadRecipeImage)
		}
	}

	return router
}
