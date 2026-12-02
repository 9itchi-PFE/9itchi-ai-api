package utils

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

type AppConfig struct {
	Port        int
	Environment string
	// SecretKey signs JWTs (HS256), EncryptionKey wraps them with AES-GCM. Shared by every service.
	SecretKey     string
	EncryptionKey string
	// InternalAPIKey is the shared secret for service-to-service calls (env INTERNAL_API_KEY).
	InternalAPIKey string
	// InternalAPIKeyRequired (env INTERNAL_API_KEY_REQUIRED, default true); false = log and allow.
	InternalAPIKeyRequired bool
	// Peer service base URLs.
	ResumeAPIURL string
	JobAPIURL    string
	// StatisticsAPIURL (env STATISTICS_API_URL) is the admin credit tracker; empty turns usage reporting and
	// admin-set tokens off.
	StatisticsAPIURL string
	// AIProviders is the fallback order (env AI_PROVIDERS, default "groq,gemini,openai": Groq's free tier reads
	// text CVs first, Gemini takes the photos Groq cannot read and whatever Groq refuses). A provider joins the
	// chain only when its API key is set (env or, with the credit tracker, an admin key). Never log the keys.
	AIProviders   []string
	GeminiAPIKey  string
	GeminiModel   string
	GeminiBaseURL string
	OpenAIAPIKey  string
	OpenAIModel   string
	OpenAIBaseURL string
	// Groq (OpenAI-compatible): model default openai/gpt-oss-120b, reasoning effort default "low" ("off" = none).
	GroqAPIKey          string
	GroqModel           string
	GroqBaseURL         string
	GroqReasoningEffort string
	// LlamaAPIKey (env LLAMA_CLOUD_API_KEY) turns on LlamaIndex Extract for CV parsing; the chain is the fallback.
	LlamaAPIKey  string
	LlamaBaseURL string
	LlamaTier    string
}

// LoadConfig loads configuration from environment variables.
func LoadConfig() AppConfig {
	defer lockConfig()()
	viper.AutomaticEnv()
	return AppConfig{
		Port:                   getIntWithDefault("PORT", 8083),
		Environment:            getStringWithDefault("ENVIRONMENT", "development"),
		SecretKey:              getStringWithDefault("ITCHI_SECRET_KEY", ""),
		EncryptionKey:          getStringWithDefault("ITCHI_ENCRYPTION_KEY", ""),
		InternalAPIKey:         getStringWithDefault("INTERNAL_API_KEY", ""),
		InternalAPIKeyRequired: getBoolWithDefault("INTERNAL_API_KEY_REQUIRED", true),
		ResumeAPIURL:           getStringWithDefault("RESUME_API_URL", "http://9itchi-resume-api:8082"),
		JobAPIURL:              getStringWithDefault("JOB_API_URL", "http://9itchi-job-api:8084"),
		StatisticsAPIURL:       getStringWithDefault("STATISTICS_API_URL", "http://9itchi-statistics-api:8090"),
		AIProviders:            splitList(getStringWithDefault("AI_PROVIDERS", "groq,gemini,openai")),
		GeminiAPIKey:           getStringWithDefault("GEMINI_API_KEY", ""),
		GeminiModel:            getStringWithDefault("GEMINI_MODEL", ""),
		GeminiBaseURL:          getStringWithDefault("GEMINI_BASE_URL", ""),
		OpenAIAPIKey:           getStringWithDefault("OPENAI_API_KEY", ""),
		OpenAIModel:            getStringWithDefault("OPENAI_MODEL", ""),
		OpenAIBaseURL:          getStringWithDefault("OPENAI_BASE_URL", ""),
		GroqAPIKey:             getStringWithDefault("GROQ_API_KEY", ""),
		GroqModel:              getStringWithDefault("GROQ_MODEL", ""),
		GroqBaseURL:            getStringWithDefault("GROQ_BASE_URL", ""),
		GroqReasoningEffort:    getStringWithDefault("GROQ_REASONING_EFFORT", ""),
		LlamaAPIKey:            getStringWithDefault("LLAMA_CLOUD_API_KEY", ""),
		LlamaBaseURL:           getStringWithDefault("LLAMA_CLOUD_BASE_URL", ""),
		LlamaTier:              getStringWithDefault("LLAMA_EXTRACT_TIER", "cost_effective"),
	}
}

// Validate fails fast on an unusable config. Only variable names are reported, never values.
func (c AppConfig) Validate() error {
	if c.Port < 1 {
		return fmt.Errorf("invalid PORT: must be a positive integer")
	}
	var bad []string
	if len(c.SecretKey) < 32 {
		bad = append(bad, "ITCHI_SECRET_KEY (min 32 chars)")
	}
	if len(c.EncryptionKey) < 32 {
		bad = append(bad, "ITCHI_ENCRYPTION_KEY (min 32 chars)")
	}
	if c.InternalAPIKeyRequired && c.InternalAPIKey == "" {
		bad = append(bad, "INTERNAL_API_KEY")
	}
	if len(bad) > 0 {
		return fmt.Errorf("required environment variables are missing or invalid: %s", strings.Join(bad, ", "))
	}
	return nil
}

func getStringWithDefault(key, defaultValue string) string {
	viper.SetDefault(key, defaultValue)
	return viper.GetString(key)
}

func getIntWithDefault(key string, defaultValue int) int {
	viper.SetDefault(key, defaultValue)
	return viper.GetInt(key)
}

func getBoolWithDefault(key string, defaultValue bool) bool {
	viper.SetDefault(key, defaultValue)
	return viper.GetBool(key)
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}
