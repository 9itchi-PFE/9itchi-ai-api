package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// LLMProvider is one pluggable AI backend. Register in the factory; the service walks the fallback chain.
type LLMProvider interface {
	Name() string
	Complete(ctx context.Context, system, prompt string) (string, error)
	Embed(ctx context.Context, text string) ([]float32, error)
}

// ProviderConfig is what a factory needs to build one provider. Never log APIKey.
// Image is a picture sent with a prompt (a photo or scan of a CV).
type Image struct {
	MediaType string // image/jpeg or image/png
	Data      []byte
}

// VisionProvider is a provider that can read an image with the prompt.
type VisionProvider interface {
	CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error)
}

type ProviderConfig struct {
	APIKey  string
	Model   string
	BaseURL string
}

type ProviderFactory map[string]func(cfg ProviderConfig) LLMProvider

// DefaultProviders lists the providers the gateway knows, by name.
func DefaultProviders() ProviderFactory {
	return ProviderFactory{
		"anthropic": func(cfg ProviderConfig) LLMProvider { return NewAnthropic(cfg) },
		"openai":    func(cfg ProviderConfig) LLMProvider { return NewOpenAI(cfg) },
	}
}

var (
	// ErrNoProvider means no provider is configured: the service answers 503.
	ErrNoProvider = errors.New("no AI provider configured")
	// ErrNotSupported is returned by a provider that cannot do the requested operation.
	ErrNotSupported = errors.New("operation not supported by this provider")
)

// Chain tries each provider in order and returns the first success.
type Chain struct {
	Providers []LLMProvider
}

func (c Chain) Complete(ctx context.Context, system, prompt string) (string, error) {
	if len(c.Providers) == 0 {
		return "", ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		out, err := p.Complete(ctx, system, prompt)
		if err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	return "", fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}

// CompleteImage tries, in order, the providers that can read images.
func (c Chain) CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error) {
	if len(c.Providers) == 0 {
		return "", ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		v, ok := p.(VisionProvider)
		if !ok {
			continue
		}
		out, err := v.CompleteImage(ctx, system, prompt, img)
		if err == nil {
			return out, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	if len(errs) == 0 {
		return "", ErrNotSupported
	}
	return "", fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}

func (c Chain) Embed(ctx context.Context, text string) ([]float32, error) {
	if len(c.Providers) == 0 {
		return nil, ErrNoProvider
	}
	var errs []string
	for _, p := range c.Providers {
		v, err := p.Embed(ctx, text)
		if err == nil {
			return v, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	return nil, fmt.Errorf("all AI providers failed: %s", strings.Join(errs, "; "))
}
