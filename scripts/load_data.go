package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"time"

	"news-retrieval-system/internal/config"
	"news-retrieval-system/internal/database"
	"news-retrieval-system/internal/models"
)

func main() {
	cfg := config.Load()
	db, err := database.NewMongoDB(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Load news data from JSON files
	newsDataPath := "./news_data"
	if _, err := os.Stat(newsDataPath); os.IsNotExist(err) {
		log.Fatalf("News data directory not found: %s", newsDataPath)
	}

	var articles []models.NewsArticle

	err = filepath.Walk(newsDataPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && filepath.Ext(path) == ".json" {
			fmt.Printf("Loading data from: %s\n", path)
			data, err := ioutil.ReadFile(path)
			if err != nil {
				return fmt.Errorf("failed to read file %s: %w", path, err)
			}

			var fileArticles []models.NewsArticle
			if err := json.Unmarshal(data, &fileArticles); err != nil {
				return fmt.Errorf("failed to parse JSON from %s: %w", path, err)
			}

			articles = append(articles, fileArticles...)
			fmt.Printf("Loaded %d articles from %s\n", len(fileArticles), path)
		}
		return nil
	})

	if err != nil {
		log.Fatalf("Failed to load news data: %v", err)
	}

	// Clear existing data and insert new articles
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	collection := db.GetNewsCollection()

	// Clear existing data
	if _, err := collection.DeleteMany(ctx, map[string]interface{}{}); err != nil {
		log.Printf("Warning: Could not clear existing data: %v", err)
	}

	if err := db.InsertArticles(ctx, articles); err != nil {
		log.Fatalf("Failed to insert articles: %v", err)
	}

	log.Printf("Successfully loaded %d articles into database", len(articles))

	// Verify data was inserted
	count, err := collection.CountDocuments(ctx, map[string]interface{}{})
	if err != nil {
		log.Fatalf("Failed to count documents: %v", err)
	}
	log.Printf("Total articles in database: %d", count)
}
