package services

import (
	"context"
	"log"
	"time"

	"news-retrieval-system/internal/database"
	"news-retrieval-system/internal/llm"
	"news-retrieval-system/internal/models"
)

type NewsService struct {
	db         *database.MongoDB
	llmService *llm.GoogleService
}

func NewNewsService(db *database.MongoDB, llmService *llm.GoogleService) *NewsService {
	return &NewsService{
		db:         db,
		llmService: llmService,
	}
}

func (s *NewsService) ProcessQuery(ctx context.Context, query string, userLocation *models.Location) (*models.NewsResponse, error) {
	analysis, err := s.llmService.AnalyzeQuery(ctx, query)
	if err != nil {
		log.Printf("LLM analysis failed, using fallback: %v", err)
		analysis = s.fallbackAnalysis(query)
	}

	var articles []models.NewsArticle
	switch analysis.Intent {
	case "category":
		if len(analysis.Concepts) > 0 {
			articles, err = s.db.GetArticlesByCategory(ctx, analysis.Concepts[0], 5)
		} else {
			articles, err = s.db.SearchArticles(ctx, query, 5)
		}
	case "source":
		if len(analysis.Entities) > 0 {
			articles, err = s.db.GetArticlesBySource(ctx, analysis.Entities[0], 5)
		} else {
			articles, err = s.db.SearchArticles(ctx, query, 5)
		}
	case "score":
		articles, err = s.db.GetArticlesByScore(ctx, 0.7, 5)
	case "nearby":
		if userLocation != nil {
			articles, err = s.db.GetNearbyArticles(ctx, userLocation.Latitude, userLocation.Longitude, 10, 5)
		} else {
			articles, err = s.db.SearchArticles(ctx, query, 5)
		}
	default:
		articles, err = s.db.SearchArticles(ctx, query, 5)
	}

	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)
	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
		Query:    query,
	}, nil
}

func (s *NewsService) enrichArticles(ctx context.Context, articles []models.NewsArticle) {
	for i := range articles {
		if s.llmService != nil && articles[i].LLMSummary == "" {
			summary, err := s.llmService.GenerateSummary(ctx, articles[i].Title, articles[i].Description)
			if err != nil {
				log.Printf("Failed to generate summary for article %s: %v", articles[i].ID, err)
				articles[i].LLMSummary = "Summary not available"
			} else {
				articles[i].LLMSummary = summary
			}
		}
	}
}

func (s *NewsService) GetArticlesByCategory(ctx context.Context, category string, limit int) (*models.NewsResponse, error) {
	articles, err := s.db.GetArticlesByCategory(ctx, category, limit)
	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
	}, nil
}

func (s *NewsService) GetArticlesBySource(ctx context.Context, source string, limit int) (*models.NewsResponse, error) {
	articles, err := s.db.GetArticlesBySource(ctx, source, limit)
	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
	}, nil
}

func (s *NewsService) GetArticlesByScore(ctx context.Context, minScore float64, limit int) (*models.NewsResponse, error) {
	articles, err := s.db.GetArticlesByScore(ctx, minScore, limit)
	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
	}, nil
}

func (s *NewsService) SearchArticles(ctx context.Context, query string, limit int) (*models.NewsResponse, error) {
	articles, err := s.db.SearchArticles(ctx, query, limit)
	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
		Query:    query,
	}, nil
}

func (s *NewsService) GetNearbyArticles(ctx context.Context, lat, lon, radius float64, limit int) (*models.NewsResponse, error) {
	articles, err := s.db.GetNearbyArticles(ctx, lat, lon, radius, limit)
	if err != nil {
		return nil, err
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
	}, nil
}

func (s *NewsService) RecordUserEvent(ctx context.Context, event models.UserEvent) error {
	return s.db.RecordUserEvent(ctx, event)
}

func (s *NewsService) GetTrendingArticles(ctx context.Context, lat, lon, radius float64, limit int) (*models.NewsResponse, error) {
	since := time.Now().Add(-24 * time.Hour)
	trendingArticles, err := s.db.GetTrendingArticles(ctx, lat, lon, radius, since, limit)
	if err != nil {
		return nil, err
	}

	articles := make([]models.NewsArticle, len(trendingArticles))
	for i, ta := range trendingArticles {
		articles[i] = ta.NewsArticle
	}

	s.enrichArticles(ctx, articles)

	return &models.NewsResponse{
		Articles: articles,
		Total:    int64(len(articles)),
	}, nil
}

func (s *NewsService) fallbackAnalysis(query string) *models.QueryAnalysis {
	analysis := &models.QueryAnalysis{
		Entities: []string{},
		Intent:   "search",
		Concepts: []string{},
	}

	queryLower := query

	if containsAny(queryLower, []string{"near", "close", "around", "location"}) {
		analysis.Intent = "nearby"
	} else if containsAny(queryLower, []string{"from", "source"}) {
		analysis.Intent = "source"
	} else if containsAny(queryLower, []string{"category", "type", "kind"}) {
		analysis.Intent = "category"
	} else if containsAny(queryLower, []string{"score", "relevance", "popular"}) {
		analysis.Intent = "score"
	}

	return analysis
}

func containsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if contains(s, substr) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}
