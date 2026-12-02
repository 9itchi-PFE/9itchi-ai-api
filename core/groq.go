package core

import "context"

const (
	groqDefaultBase  = "https://api.groq.com/openai/v1"
	groqDefaultModel = "openai/gpt-oss-120b"
	// groqDefaultEffort keeps gpt-oss's reasoning short: the free tier allows about 8 000 tokens a minute, and
	// reading a CV is extraction, not reasoning.
	groqDefaultEffort = "low"
)

// Groq calls Groq's OpenAI-compatible API. Its default model (gpt-oss-120b) reads text only, so Groq is
// deliberately not a VisionProvider: the chain sends photos and scans of CVs to the next provider (Gemini).
// It wraps the OpenAI client instead of embedding it, so OpenAI's CompleteImage is not promoted.
type Groq struct {
	api *OpenAI
}

// NewGroq fills Groq's defaults (base URL, gpt-oss-120b, low reasoning effort; "off" sends none) and always
// asks for JSON replies: every prompt of the gateway wants one JSON object.
func NewGroq(cfg ProviderConfig) *Groq {
	if cfg.BaseURL == "" {
		cfg.BaseURL = groqDefaultBase
	}
	if cfg.Model == "" {
		cfg.Model = groqDefaultModel
	}
	switch cfg.ReasoningEffort {
	case "":
		cfg.ReasoningEffort = groqDefaultEffort
	case "off": // a model without reasoning (llama...) refuses the parameter
		cfg.ReasoningEffort = ""
	}
	cfg.JSONMode = true
	return &Groq{api: newOpenAICompatible("groq", cfg)}
}

func (g *Groq) Name() string { return "groq" }

func (g *Groq) Complete(ctx context.Context, system, prompt string) (string, error) {
	return g.api.Complete(ctx, system, prompt)
}
