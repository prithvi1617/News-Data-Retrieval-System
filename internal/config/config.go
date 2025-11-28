package config

import (
	"os"
	"strconv"
)

type Config struct {
	ServerPort   string
	MongoDBURI   string
	DatabaseName string
	RedisURL     string

	// LLM Configuration
	LLMProvider  string
	GoogleAPIKey string
	OllamaURL    string
	OllamaModel  string
	OpenAIAPIKey string
}

func Load() *Config {
	return &Config{
		ServerPort:   getEnv("SERVER_PORT", "8080"),
		MongoDBURI:   getEnv("MONGODB_URI", "dummy-key"),
		DatabaseName: getEnv("DATABASE_NAME", "news_db"),
		RedisURL:     getEnv("REDIS_URL", "redis://localhost:6379"),
		OpenAIAPIKey: getEnv("OPENAI_API_KEY", ""),
		LLMProvider:  getEnv("LLM_PROVIDER", "google"),
		GoogleAPIKey: getEnv("GOOGLE_API_KEY", "dummy-key"),
		OllamaURL:    getEnv("OLLAMA_URL", "http://localhost:11434"),
		OllamaModel:  getEnv("OLLAMA_MODEL", "llama2:7b"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
