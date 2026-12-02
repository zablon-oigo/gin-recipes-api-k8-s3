package repositories

import (
	"context"
	"regexp"
	"time"

	"gin-recipes-api/models"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type RecipeRepository struct {
	collection *mongo.Collection
}

func NewRecipeRepository(db *mongo.Database) *RecipeRepository {
	return &RecipeRepository{
		collection: db.Collection("recipes"),
	}
}

func (r *RecipeRepository) Create(ctx context.Context, recipe *models.Recipe) error {
	result, err := r.collection.InsertOne(ctx, recipe)
	if err != nil {
		return err
	}

	recipe.ID = result.InsertedID.(bson.ObjectID)

	return nil
}

func (r *RecipeRepository) FindAll(ctx context.Context) ([]models.Recipe, error) {
	cursor, err := r.collection.Find(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	recipes := make([]models.Recipe, 0)

	if err := cursor.All(ctx, &recipes); err != nil {
		return nil, err
	}

	return recipes, nil
}

func (r *RecipeRepository) FindByID(ctx context.Context, id bson.ObjectID) (*models.Recipe, error) {
	var recipe models.Recipe

	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&recipe)
	if err != nil {
		return nil, err
	}

	return &recipe, nil
}

func (r *RecipeRepository) Update(ctx context.Context, id bson.ObjectID, recipe *models.Recipe) error {
	update := bson.M{
		"$set": bson.M{
			"name":        recipe.Name,
			"description": recipe.Description,
			"tags":        recipe.Tags,
			"ingredients": recipe.Ingredients,
			"steps":       recipe.Steps,
			"imageURL":    recipe.ImageURL,
			"imageKey":    recipe.ImageKey,
			"updatedAt":   time.Now().UTC(),
		},
	}

	result, err := r.collection.UpdateOne(
		ctx,
		bson.M{"_id": id},
		update,
	)
	if err != nil {
		return err
	}

	if result.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}

	return nil
}

func (r *RecipeRepository) Delete(ctx context.Context, id bson.ObjectID) error {
	result, err := r.collection.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}

	return nil
}

func (r *RecipeRepository) SearchByTag(ctx context.Context, tag string) ([]models.Recipe, error) {
	filter := bson.M{
		"tags": bson.M{
			"$regex":   "^" + regexp.QuoteMeta(tag) + "$",
			"$options": "i",
		},
	}

	cursor, err := r.collection.Find(ctx, filter)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	recipes := make([]models.Recipe, 0)

	if err := cursor.All(ctx, &recipes); err != nil {
		return nil, err
	}

	return recipes, nil
}
