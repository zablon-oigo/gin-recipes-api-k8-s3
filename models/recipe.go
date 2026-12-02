package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Ingredient struct {
	Name     string `json:"name" bson:"name"`
	Quantity string `json:"quantity" bson:"quantity"`
	Type     string `json:"type" bson:"type"`
}

type Recipe struct {
	ID          bson.ObjectID `json:"id" bson:"_id,omitempty"`
	Name        string        `json:"name" bson:"name"`
	Description string        `json:"description" bson:"description"`
	Tags        []string      `json:"tags" bson:"tags"`
	Ingredients []Ingredient  `json:"ingredients" bson:"ingredients"`
	Steps       []string      `json:"steps" bson:"steps"`
	ImageURL    string        `json:"imageURL" bson:"imageURL"`
	ImageKey    string        `json:"-" bson:"imageKey,omitempty"`
	PublishedAt time.Time     `json:"publishedAt" bson:"publishedAt"`
	CreatedAt   time.Time     `json:"createdAt" bson:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt" bson:"updatedAt"`
}
