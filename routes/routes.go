package routes

import (
	"gin-recipes-api/handlers"
	"gin-recipes-api/middleware"

	"github.com/gin-gonic/gin"
)

func SetupRoutes(
	recipeHandler *handlers.RecipeHandler,
	authHandler *handlers.AuthHandler,
) *gin.Engine {

	router := gin.Default()

	api := router.Group("/api/v1")
	{
		// Public authentication endpoints
		authRoutes := api.Group("/auth")
		{
			authRoutes.POST("/register", authHandler.Register)
			authRoutes.POST("/login", authHandler.Login)
		}

		// Public recipe endpoints
		recipes := api.Group("/recipes")
		{
			recipes.GET("", recipeHandler.ListRecipes)
			recipes.GET("/search", recipeHandler.SearchRecipes)
			recipes.GET("/:id", recipeHandler.GetRecipe)
		}

		// Protected recipe endpoints
		// protected := recipes.Group("")
		// protected.Use(middleware.APIKeyAuth())
		protectedRecipes := api.Group("/recipes")
		protectedRecipes.Use(middleware.JWTAuth())
		{
			protectedRecipes.POST("", recipeHandler.CreateRecipe)
			protectedRecipes.PUT("/:id", recipeHandler.UpdateRecipe)
			protectedRecipes.DELETE("/:id", recipeHandler.DeleteRecipe)
		}
	}

	return router
}
