package database

import (
	"context"
	"fmt"
	"log"
	"time"

	"news-retrieval-system/internal/config"
	"news-retrieval-system/internal/models"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type MongoDB struct {
	client *mongo.Client
	db     *mongo.Database
}

func NewMongoDB(cfg *config.Config) (*MongoDB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoDBURI))
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MongoDB: %w", err)
	}

	err = client.Ping(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to ping MongoDB: %w", err)
	}

	db := client.Database(cfg.DatabaseName)
	createIndexes(db)
	log.Println("Connected to MongoDB successfully")
	return &MongoDB{client: client, db: db}, nil
}

func createIndexes(db *mongo.Database) {
	ctx := context.Background()
	newsCollection := db.Collection("news_articles")
	newsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "category", Value: 1}},
	})

	newsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "source_name", Value: 1}},
	})

	newsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "publication_date", Value: -1}},
	})

	// Create 2dsphere index for location-based queries
	newsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "location", Value: "2dsphere"}},
	})

	eventsCollection := db.Collection("user_events")
	eventsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "timestamp", Value: -1}},
	})
	eventsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "location", Value: "2dsphere"}},
	})
	eventsCollection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "article_id", Value: 1}},
	})
}

func (m *MongoDB) GetNewsCollection() *mongo.Collection {
	return m.db.Collection("news_articles")
}

func (m *MongoDB) GetEventsCollection() *mongo.Collection {
	return m.db.Collection("user_events")
}

func (m *MongoDB) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.client.Disconnect(ctx)
}

func (m *MongoDB) InsertArticles(ctx context.Context, articles []models.NewsArticle) error {
	collection := m.GetNewsCollection()
	var documents []interface{}
	for _, article := range articles {
		doc := bson.M{
			"_id":              article.ID,
			"title":            article.Title,
			"description":      article.Description,
			"url":              article.URL,
			"publication_date": article.PublicationDate,
			"source_name":      article.SourceName,
			"category":         article.Category,
			"relevance_score":  article.RelevanceScore,
			"location": bson.M{
				"type":        "Point",
				"coordinates": []float64{article.Longitude, article.Latitude},
			},
			"llm_summary": article.LLMSummary,
		}
		documents = append(documents, doc)
	}

	_, err := collection.InsertMany(ctx, documents)
	return err
}

func (m *MongoDB) GetArticlesByCategory(ctx context.Context, category string, limit int) ([]models.NewsArticle, error) {
	collection := m.GetNewsCollection()

	filter := bson.M{"category": bson.M{"$in": []string{category}}}
	opts := options.Find().
		SetSort(bson.D{{Key: "publication_date", Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []models.NewsArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (m *MongoDB) GetArticlesBySource(ctx context.Context, source string, limit int) ([]models.NewsArticle, error) {
	collection := m.GetNewsCollection()

	filter := bson.M{"source_name": source}
	opts := options.Find().
		SetSort(bson.D{{Key: "publication_date", Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []models.NewsArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (m *MongoDB) GetArticlesByScore(ctx context.Context, minScore float64, limit int) ([]models.NewsArticle, error) {
	collection := m.GetNewsCollection()

	filter := bson.M{"relevance_score": bson.M{"$gte": minScore}}
	opts := options.Find().
		SetSort(bson.D{{Key: "relevance_score", Value: -1}}).
		SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []models.NewsArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (m *MongoDB) SearchArticles(ctx context.Context, query string, limit int) ([]models.NewsArticle, error) {
	collection := m.GetNewsCollection()

	filter := bson.M{
		"$or": []bson.M{
			{"title": bson.M{"$regex": query, "$options": "i"}},
			{"description": bson.M{"$regex": query, "$options": "i"}},
		},
	}

	opts := options.Find().SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []models.NewsArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (m *MongoDB) GetNearbyArticles(ctx context.Context, lat, lon, radius float64, limit int) ([]models.NewsArticle, error) {
	collection := m.GetNewsCollection()

	filter := bson.M{
		"location": bson.M{
			"$near": bson.M{
				"$geometry": bson.M{
					"type":        "Point",
					"coordinates": []float64{lon, lat},
				},
				"$maxDistance": radius * 1000000, // Convert km to meters
			},
		},
	}

	opts := options.Find().SetLimit(int64(limit))

	cursor, err := collection.Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var articles []models.NewsArticle
	if err := cursor.All(ctx, &articles); err != nil {
		return nil, err
	}

	return articles, nil
}

func (m *MongoDB) RecordUserEvent(ctx context.Context, event models.UserEvent) error {
	collection := m.GetEventsCollection()
	doc := bson.M{
		"user_id":    event.UserID,
		"article_id": event.ArticleID,
		"event_type": event.EventType,
		"location": bson.M{
			"type":        "Point",
			"coordinates": []float64{event.Location.Longitude, event.Location.Latitude},
		},
		"timestamp": event.Timestamp,
	}

	_, err := collection.InsertOne(ctx, doc)
	return err
}

type TrendingArticle struct {
	models.NewsArticle
	TrendScore float64 `json:"trend_score" bson:"trend_score"`
}

func (m *MongoDB) GetTrendingArticles(ctx context.Context, lat, lon, radius float64, since time.Time, limit int) ([]TrendingArticle, error) {
	eventsCollection := m.GetEventsCollection()
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"timestamp": bson.M{"$gte": since},
			"location": bson.M{
				"$geoWithin": bson.M{
					"$centerSphere": []interface{}{
						[]float64{lon, lat},
						radius / 6378.1, // Convert km to radians (Earth radius ~6378.1 km)
					},
				},
			},
		}}},

		// Group by article and count events
		bson.D{{Key: "$group", Value: bson.M{
			"_id":          "$article_id",
			"eventCount":   bson.M{"$sum": 1},
			"lastActivity": bson.M{"$max": "$timestamp"},
		}}},

		// Sort by event count and recency
		bson.D{{Key: "$sort", Value: bson.M{
			"eventCount":   -1,
			"lastActivity": -1,
		}}},

		// Limit results
		bson.D{{Key: "$limit", Value: int64(limit)}},

		// Lookup article details
		bson.D{{Key: "$lookup", Value: bson.M{
			"from":         "news_articles",
			"localField":   "_id",
			"foreignField": "_id",
			"as":           "article",
		}}},

		// Unwind article array
		bson.D{{Key: "$unwind", Value: bson.M{
			"path":                       "$article",
			"preserveNullAndEmptyArrays": false,
		}}},

		// Project final result
		bson.D{{Key: "$project", Value: bson.M{
			"article":     "$article",
			"trend_score": "$eventCount",
		}}},
	}

	cursor, err := eventsCollection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var results []struct {
		Article    models.NewsArticle `bson:"article"`
		TrendScore float64            `bson:"trend_score"`
	}

	if err := cursor.All(ctx, &results); err != nil {
		return nil, err
	}

	var trendingArticles []TrendingArticle
	for _, result := range results {
		trendingArticles = append(trendingArticles, TrendingArticle{
			NewsArticle: result.Article,
			TrendScore:  result.TrendScore,
		})
	}

	return trendingArticles, nil
}
