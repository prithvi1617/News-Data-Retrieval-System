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

type GoogleService struct {
	apiKey string
	model  string
	client *http.Client
}

type GoogleRequest struct {
	Contents []Content `json:"contents"`
}

type Content struct {
	Parts []Part `json:"parts"`
}

type Part struct {
	Text string `json:"text"`
}

type GoogleResponse struct {
	Candidates []Candidate `json:"candidates"`
}

type Candidate struct {
	Content Content `json:"content"`
}

func NewGoogleService(apiKey string) *GoogleService {
	fmt.Println("APIKEY---GOOGLE----", apiKey)
	if apiKey == "" {
		log.Println("⚠️  Google API key not provided - running without LLM features")
		return nil
	}

	log.Println("✅ Google Gemini client initialized successfully")
	return &GoogleService{
		apiKey: apiKey,
		model:  "gemini-2.0-flash-001",
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (s *GoogleService) AnalyzeQuery(ctx context.Context, query string) (*models.QueryAnalysis, error) {
	if s == nil {
		log.Println("🔄 Using fallback analysis (no Google Gemini)")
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

	log.Printf("🤖 Sending query to Google Gemini: %s", query)

	requestBody := GoogleRequest{
		Contents: []Content{
			{
				Parts: []Part{
					{
						Text: prompt,
					},
				},
			},
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		log.Printf("❌ Failed to marshal Google request: %v", err)
		return nil, fmt.Errorf("failed to marshal Google request: %w", err)
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1/models/%s:generateContent?key=%s",
		s.model, s.apiKey)

	log.Printf("🔗 Calling Google Gemini API with model: %s", s.model)

	resp, err := s.client.Post(
		url,
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		log.Printf("❌ Google Gemini API request failed: %v", err)
		return nil, fmt.Errorf("Google Gemini API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Google Gemini API returned status: %d", resp.StatusCode)

		var errorResp map[string]interface{}
		if err := json.NewDecoder(resp.Body).Decode(&errorResp); err == nil {
			log.Printf("❌ Google API error details: %v", errorResp)
		}

		return s.tryAlternativeModel(ctx, prompt)
	}

	var googleResp GoogleResponse
	if err := json.NewDecoder(resp.Body).Decode(&googleResp); err != nil {
		log.Printf("❌ Failed to decode Google response: %v", err)
		return nil, fmt.Errorf("failed to decode Google response: %w", err)
	}

	if len(googleResp.Candidates) == 0 || len(googleResp.Candidates[0].Content.Parts) == 0 {
		log.Println("❌ Google Gemini returned empty response")
		return nil, fmt.Errorf("Google Gemini returned empty response")
	}

	content := strings.TrimSpace(googleResp.Candidates[0].Content.Parts[0].Text)
	log.Printf("✅ Google Gemini response received: %s", content)
	jsonStart := strings.Index(content, "{")
	jsonEnd := strings.LastIndex(content, "}") + 1
	if jsonStart >= 0 && jsonEnd > jsonStart {
		content = content[jsonStart:jsonEnd]
	} else {
		log.Printf("❌ No JSON found in response, using raw: %s", content)
	}

	var analysis models.QueryAnalysis
	if err := json.Unmarshal([]byte(content), &analysis); err != nil {
		log.Printf("❌ Failed to parse Google Gemini JSON response: %v", err)
		log.Printf("Raw response: %s", content)
		return nil, fmt.Errorf("failed to parse Google Gemini response: %w", err)
	}

	log.Printf("🔍 Analysis result - Entities: %v, Intent: %s, Concepts: %v",
		analysis.Entities, analysis.Intent, analysis.Concepts)

	return &analysis, nil
}

func (s *GoogleService) tryAlternativeModel(ctx context.Context, prompt string) (*models.QueryAnalysis, error) {
	log.Println("🔄 Trying alternative Gemini models...")
	alternativeModels := []string{
		"gemini-2.0-flash",
		"gemini-2.0-flash-lite-001",
		"gemini-2.0-flash-lite",
		"gemini-2.5-flash",
		"gemini-2.5-flash-lite",
	}

	for _, model := range alternativeModels {
		log.Printf("🔄 Trying model: %s", model)

		url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1/models/%s:generateContent?key=%s",
			model, s.apiKey)

		requestBody := GoogleRequest{
			Contents: []Content{
				{
					Parts: []Part{
						{
							Text: prompt,
						},
					},
				},
			},
		}

		jsonData, err := json.Marshal(requestBody)
		if err != nil {
			log.Printf("❌ Failed to marshal for model %s: %v", model, err)
			continue
		}

		resp, err := s.client.Post(url, "application/json", bytes.NewBuffer(jsonData))
		if err != nil {
			log.Printf("❌ Request failed for model %s: %v", model, err)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			var googleResp GoogleResponse
			if err := json.NewDecoder(resp.Body).Decode(&googleResp); err != nil {
				log.Printf("❌ Failed to decode response for model %s: %v", model, err)
				continue
			}

			if len(googleResp.Candidates) > 0 && len(googleResp.Candidates[0].Content.Parts) > 0 {
				content := strings.TrimSpace(googleResp.Candidates[0].Content.Parts[0].Text)
				log.Printf("✅ Success with model %s: %s", model, content)
				jsonStart := strings.Index(content, "{")
				jsonEnd := strings.LastIndex(content, "}") + 1
				if jsonStart >= 0 && jsonEnd > jsonStart {
					content = content[jsonStart:jsonEnd]
				}

				var analysis models.QueryAnalysis
				if err := json.Unmarshal([]byte(content), &analysis); err != nil {
					log.Printf("❌ Failed to parse JSON for model %s: %v", model, err)
					continue
				}

				log.Printf("✅ Successfully using model: %s", model)
				s.model = model // Update to working model
				return &analysis, nil
			}
		} else {
			log.Printf("❌ Model %s returned status: %d", model, resp.StatusCode)
		}
	}

	log.Println("❌ All Gemini models failed, using fallback analysis")
	queryStart := strings.Index(prompt, "Query: \"") + 8
	queryEnd := strings.Index(prompt[queryStart:], "\"") + queryStart
	originalQuery := prompt[queryStart:queryEnd]
	return s.FallbackAnalysis(originalQuery), nil
}

func (s *GoogleService) GenerateSummary(ctx context.Context, title, description string) (string, error) {
	if s == nil {
		return s.SimpleSummary(title, description), nil
	}

	prompt := fmt.Sprintf(`Create a concise 1-2 sentence summary of this news article:

Title: %s
Description: %s

Provide only the summary, no additional text.`, title, description)

	requestBody := GoogleRequest{
		Contents: []Content{
			{
				Parts: []Part{
					{
						Text: prompt,
					},
				},
			},
		},
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		log.Printf("❌ Failed to marshal Google summary request: %v", err)
		return s.SimpleSummary(title, description), nil
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1/models/%s:generateContent?key=%s",
		s.model, s.apiKey)

	resp, err := s.client.Post(
		url,
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		log.Printf("❌ Google Gemini summary API request failed: %v", err)
		return s.SimpleSummary(title, description), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Google Gemini summary API returned status: %d", resp.StatusCode)
		return s.SimpleSummary(title, description), nil
	}

	var googleResp GoogleResponse
	if err := json.NewDecoder(resp.Body).Decode(&googleResp); err != nil {
		log.Printf("❌ Failed to decode Google summary response: %v", err)
		return s.SimpleSummary(title, description), nil
	}

	if len(googleResp.Candidates) == 0 || len(googleResp.Candidates[0].Content.Parts) == 0 {
		log.Println("❌ Google Gemini returned empty summary response")
		return s.SimpleSummary(title, description), nil
	}

	summary := strings.TrimSpace(googleResp.Candidates[0].Content.Parts[0].Text)
	log.Printf("✅ Generated summary: %s", summary)

	return summary, nil
}

func (s *GoogleService) SimpleSummary(title, description string) string {
	if len(description) < 100 {
		return description
	}

	sentences := strings.Split(description, ".")
	if len(sentences) > 1 {
		return strings.TrimSpace(sentences[0]) + "."
	}

	if len(description) > 150 {
		return description[:150] + "..."
	}

	return description
}

func (s *GoogleService) FallbackAnalysis(query string) *models.QueryAnalysis {
	log.Printf("🔄 Using fallback analysis for: %s", query)

	analysis := &models.QueryAnalysis{
		Entities: []string{},
		Intent:   "search",
		Concepts: []string{},
	}

	queryLower := strings.ToLower(query)

	if containsAny(queryLower, []string{"near", "close", "around", "location", "here", "local"}) {
		analysis.Intent = "nearby"
	} else if containsAny(queryLower, []string{"from", "source", "published by"}) {
		analysis.Intent = "source"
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

func containsAny(s string, substrs []string) bool {
	for _, substr := range substrs {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}
