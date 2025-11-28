package models

import (
	"time"
)

type NewsArticle struct {
	ID              string    `json:"id" bson:"_id"`
	Title           string    `json:"title" bson:"title"`
	Description     string    `json:"description" bson:"description"`
	URL             string    `json:"url" bson:"url"`
	PublicationDate time.Time `json:"publication_date" bson:"publication_date"`
	SourceName      string    `json:"source_name" bson:"source_name"`
	Category        []string  `json:"category" bson:"category"`
	RelevanceScore  float64   `json:"relevance_score" bson:"relevance_score"`
	Latitude        float64   `json:"latitude,omitempty" bson:"-"`
	Longitude       float64   `json:"longitude,omitempty" bson:"-"`
	LLMSummary      string    `json:"llm_summary,omitempty" bson:"llm_summary,omitempty"`
}

type QueryAnalysis struct {
	Entities []string `json:"entities"`
	Intent   string   `json:"intent"`
	Concepts []string `json:"concepts"`
}

type NewsResponse struct {
	Articles []NewsArticle `json:"articles"`
	Total    int64         `json:"total"`
	Query    string        `json:"query,omitempty"`
}

type UserEvent struct {
	UserID    string    `json:"user_id" bson:"user_id"`
	ArticleID string    `json:"article_id" bson:"article_id"`
	EventType string    `json:"event_type" bson:"event_type"` // view, click, share
	Location  Location  `json:"location" bson:"location"`
	Timestamp time.Time `json:"timestamp" bson:"timestamp"`
}

type Location struct {
	Latitude  float64 `json:"latitude" bson:"latitude"`
	Longitude float64 `json:"longitude" bson:"longitude"`
}

type TrendingRequest struct {
	Latitude  float64 `form:"lat" binding:"required"`
	Longitude float64 `form:"lon" binding:"required"`
	Limit     int     `form:"limit" binding:"min=1,max=50"`
	Radius    float64 `form:"radius"` // in kilometers
}

type TrendingArticle struct {
	NewsArticle
	TrendScore float64 `json:"trend_score" bson:"trend_score"`
}
