package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"news-retrieval-system/internal/models"
)

type OllamaService struct {
	baseURL string
	model   string
	client  *http.Client
}

type OllamaRequest struct {
	Model   string  `json:"model"`
	Prompt  string  `json:"prompt"`
	Stream  bool    `json:"stream"`
	Options Options `json:"options"`
}

type Options struct {
	Temperature float64 `json:"temperature"`
}

type OllamaResponse struct {
	Model    string `json:"model"`
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

func NewOllamaService(baseURL, model string) *OllamaService {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if model == "" {
		model = "llama2:7b" // Default model
	}

	log.Printf("🔄 Initializing Ollama service with URL: %s, Model: %s", baseURL, model)

	return &OllamaService{
		baseURL: baseURL,
		model:   model,
		client: &http.Client{
			Timeout: 60 * time.Second, // Longer timeout for local models
		},
	}
}

func (s *OllamaService) AnalyzeQuery(ctx context.Context, query string) (*models.QueryAnalysis, error) {
	// Check if Ollama service is available
	if s == nil {
		log.Println("🔄 Using fallback analysis (no Ollama)")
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
- "Top sports news" -> {"entities": [], "intent": "category", "concepts": ["sports"]}

Return only valid JSON, no other text.`, query)

	log.Printf("🤖 Sending query to Ollama: %s", query)

	requestBody := OllamaRequest{
		Model:  s.model,
		Prompt: prompt,
		Stream: false,
		Options: Options{
			Temperature: 0.1, // Lower temperature for more consistent JSON
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		log.Printf("❌ Failed to marshal Ollama request: %v", err)
		return nil, fmt.Errorf("failed to marshal Ollama request: %w", err)
	}

	resp, err := s.client.Post(
		fmt.Sprintf("%s/api/generate", s.baseURL),
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		log.Printf("❌ Ollama API request failed: %v", err)
		return nil, fmt.Errorf("Ollama API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ollama API returned status: %d", resp.StatusCode)
		return nil, fmt.Errorf("Ollama API returned status: %d", resp.StatusCode)
	}

	var ollamaResp OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		log.Printf("❌ Failed to decode Ollama response: %v", err)
		return nil, fmt.Errorf("failed to decode Ollama response: %w", err)
	}

	// Clean the response - remove any non-JSON text
	content := strings.TrimSpace(ollamaResp.Response)

	// Extract JSON from response (in case model adds extra text)
	jsonStart := strings.Index(content, "{")
	jsonEnd := strings.LastIndex(content, "}") + 1
	if jsonStart >= 0 && jsonEnd > jsonStart {
		content = content[jsonStart:jsonEnd]
	} else {
		log.Printf("❌ No JSON found in Ollama response: %s", content)
		return nil, fmt.Errorf("no JSON found in Ollama response")
	}

	log.Printf("✅ Ollama response received: %s", content)

	var analysis models.QueryAnalysis
	if err := json.Unmarshal([]byte(content), &analysis); err != nil {
		log.Printf("❌ Failed to parse Ollama JSON response: %v", err)
		log.Printf("Raw response: %s", content)
		return nil, fmt.Errorf("failed to parse Ollama response: %w", err)
	}

	log.Printf("🔍 Analysis result - Entities: %v, Intent: %s, Concepts: %v",
		analysis.Entities, analysis.Intent, analysis.Concepts)

	return &analysis, nil
}

func (s *OllamaService) GenerateSummary(ctx context.Context, title, description string) (string, error) {
	if s == nil {
		// Fallback summary without Ollama
		summary := fmt.Sprintf("Summary: %s. %s", title, description)
		if len(summary) > 200 {
			summary = summary[:200] + "..."
		}
		return summary, nil
	}

	prompt := fmt.Sprintf(`Create a concise 1-2 sentence summary of this news article:

Title: %s
Description: %s

Summary:`, title, description)

	requestBody := OllamaRequest{
		Model:  s.model,
		Prompt: prompt,
		Stream: false,
		Options: Options{
			Temperature: 0.3,
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		log.Printf("❌ Failed to marshal Ollama summary request: %v", err)
		return "", fmt.Errorf("failed to marshal Ollama request: %w", err)
	}

	resp, err := s.client.Post(
		fmt.Sprintf("%s/api/generate", s.baseURL),
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		log.Printf("❌ Ollama summary API request failed: %v", err)
		return "", fmt.Errorf("Ollama API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ollama summary API returned status: %d", resp.StatusCode)
		return "", fmt.Errorf("Ollama API returned status: %d", resp.StatusCode)
	}

	var ollamaResp OllamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&ollamaResp); err != nil {
		log.Printf("❌ Failed to decode Ollama summary response: %v", err)
		return "", fmt.Errorf("failed to decode Ollama response: %w", err)
	}

	summary := strings.TrimSpace(ollamaResp.Response)
	log.Printf("✅ Generated summary: %s", summary)

	return summary, nil
}

// FallbackAnalysis provides basic query analysis without LLM
func (s *OllamaService) FallbackAnalysis(query string) *models.QueryAnalysis {
	log.Printf("🔄 Using fallback analysis for: %s", query)

	analysis := &models.QueryAnalysis{
		Entities: []string{},
		Intent:   "search",
		Concepts: []string{},
	}

	queryLower := strings.ToLower(query)

	// Enhanced keyword detection
	if containsAny(queryLower, []string{"near", "close", "around", "location", "here", "local"}) {
		analysis.Intent = "nearby"
	} else if containsAny(queryLower, []string{"from", "source", "published by"}) {
		analysis.Intent = "source"
		// Try to extract source name
		if strings.Contains(queryLower, "bbc") {
			analysis.Entities = append(analysis.Entities, "BBC")
		}
		if strings.Contains(queryLower, "reuters") {
			analysis.Entities = append(analysis.Entities, "Reuters")
		}
		if strings.Contains(queryLower, "cnn") {
			analysis.Entities = append(analysis.Entities, "CNN")
		}
		if strings.Contains(queryLower, "new york times") || strings.Contains(queryLower, "nytimes") {
			analysis.Entities = append(analysis.Entities, "New York Times")
		}
	} else if containsAny(queryLower, []string{"category", "type", "kind", "sports", "technology", "business", "politics"}) {
		analysis.Intent = "category"
		// Extract category from common terms
		if strings.Contains(queryLower, "sports") {
			analysis.Concepts = append(analysis.Concepts, "Sports")
		}
		if strings.Contains(queryLower, "technology") || strings.Contains(queryLower, "tech") {
			analysis.Concepts = append(analysis.Concepts, "Technology")
		}
		if strings.Contains(queryLower, "business") {
			analysis.Concepts = append(analysis.Concepts, "Business")
		}
		if strings.Contains(queryLower, "politics") {
			analysis.Concepts = append(analysis.Concepts, "Politics")
		}
		if strings.Contains(queryLower, "science") {
			analysis.Concepts = append(analysis.Concepts, "Science")
		}
		if strings.Contains(queryLower, "entertainment") {
			analysis.Concepts = append(analysis.Concepts, "Entertainment")
		}
	} else if containsAny(queryLower, []string{"score", "relevance", "popular", "top", "best", "high quality"}) {
		analysis.Intent = "score"
	}

	// Extract additional entities
	if strings.Contains(queryLower, "elon musk") {
		analysis.Entities = append(analysis.Entities, "Elon Musk")
	}
	if strings.Contains(queryLower, "tesla") {
		analysis.Entities = append(analysis.Entities, "Tesla")
	}
	if strings.Contains(queryLower, "apple") {
		analysis.Entities = append(analysis.Entities, "Apple")
	}
	if strings.Contains(queryLower, "google") {
		analysis.Entities = append(analysis.Entities, "Google")
	}

	log.Printf("🔄 Fallback analysis - Intent: %s, Entities: %v, Concepts: %v",
		analysis.Intent, analysis.Entities, analysis.Concepts)

	return analysis
}
