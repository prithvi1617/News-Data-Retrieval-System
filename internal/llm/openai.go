package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"news-retrieval-system/internal/models"

	openai "github.com/sashabaranov/go-openai"
)

type OpenAIService struct {
	client *openai.Client
}

func NewOpenAIService(apiKey string) *OpenAIService {
	fmt.Println("APIKEY---OPENAI----", apiKey)
	if apiKey == "" {
		log.Println("⚠️  OpenAI API key not provided - running without LLM features")

		return nil
	}
	client := openai.NewClient(apiKey)
	log.Println("✅ OpenAI client initialized successfully")

	return &OpenAIService{client: client}
}

func (s *OpenAIService) AnalyzeQuery(ctx context.Context, query string) (*models.QueryAnalysis, error) {
	// Check if LLM service is available
	if s == nil || s.client == nil {
		log.Println("🔄 Using fallback analysis (no LLM)")
		return s.FallbackAnalysis(query), nil
	}

	prompt := fmt.Sprintf(`Analyze the following news query and extract entities, intent, and key concepts.

Query: "%s"

Return the analysis in JSON format with this structure:
{
    "entities": ["list", "of", "entities"],
    "intent": "primary_intent",
    "concepts": ["key", "concepts", "topics"]
}

Possible intents: category, source, score, search, nearby

Examples:
- "Latest technology news from BBC" -> {"entities": ["BBC"], "intent": "source", "concepts": ["technology"]}
- "News about Elon Musk near Palo Alto" -> {"entities": ["Elon Musk", "Palo Alto"], "intent": "nearby", "concepts": ["business", "technology"]}
- "Top sports news" -> {"entities": [], "intent": "category", "concepts": ["sports"]}`, query)

	log.Printf("🤖 Sending query to OpenAI: %s", query)

	resp, err := s.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: openai.GPT3Dot5Turbo,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: "You are a news query analyzer. Extract entities, intent, and concepts from news queries. Return only valid JSON.",
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: prompt,
			},
		},
		MaxTokens:   500,
		Temperature: 0.1, // Lower temperature for more consistent JSON
	})

	if err != nil {
		log.Printf("❌ OpenAI API error: %v", err)
		return nil, fmt.Errorf("OpenAI API error: %w", err)
	}

	// Check if we got a valid response
	if len(resp.Choices) == 0 {
		log.Println("❌ OpenAI returned empty choices")
		return nil, fmt.Errorf("OpenAI returned empty response")
	}

	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	log.Printf("✅ OpenAI response received: %s", content)

	var analysis models.QueryAnalysis
	if err := json.Unmarshal([]byte(content), &analysis); err != nil {
		log.Printf("❌ Failed to parse OpenAI JSON response: %v", err)
		log.Printf("Raw response: %s", content)
		return nil, fmt.Errorf("failed to parse OpenAI response: %w", err)
	}

	log.Printf("🔍 Analysis result - Entities: %v, Intent: %s, Concepts: %v",
		analysis.Entities, analysis.Intent, analysis.Concepts)

	return &analysis, nil
}

func (s *OpenAIService) GenerateSummary(ctx context.Context, title, description string) (string, error) {
	if s.client == nil {
		// Fallback summary
		return fmt.Sprintf("Summary: %s. %s", title, description), nil
	}

	content := fmt.Sprintf("Title: %s\nDescription: %s", title, description)

	resp, err := s.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: openai.GPT3Dot5Turbo,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: "You are a news summarizer. Create a concise 1-2 sentence summary of the news article.",
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: content,
			},
		},
		MaxTokens: 100,
	})
	if err != nil {
		return "", fmt.Errorf("failed to generate summary with OpenAI: %w", err)
	}

	return strings.TrimSpace(resp.Choices[0].Message.Content), nil
}

// FallbackAnalysis provides basic query analysis without LLM
func (s *OpenAIService) FallbackAnalysis(query string) *models.QueryAnalysis {
	analysis := &models.QueryAnalysis{
		Entities: []string{},
		Intent:   "search",
		Concepts: []string{},
	}

	queryLower := strings.ToLower(query)

	// Simple intent detection
	if strings.Contains(queryLower, "near") || strings.Contains(queryLower, "close") {
		analysis.Intent = "nearby"
	} else if strings.Contains(queryLower, "from") {
		analysis.Intent = "source"
	} else if strings.Contains(queryLower, "category") || strings.Contains(queryLower, "type of") {
		analysis.Intent = "category"
	} else if strings.Contains(queryLower, "score") || strings.Contains(queryLower, "relevance") {
		analysis.Intent = "score"
	}

	return analysis
}
