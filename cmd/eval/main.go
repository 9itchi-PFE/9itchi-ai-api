// Command eval asks the configured AI providers every case of eval/cases (and eval/cases/private, for real CVs that
// are never committed) and writes the verdicts as Markdown to stdout and to eval/report.md (gitignored).
//
//	GEMINI_API_KEY=... OPENAI_API_KEY=... go run ./cmd/eval            # all cases
//	go run ./cmd/eval -only draft                                      # one operation
//
// It needs only the provider keys (not the secrets of the service), reads nothing from a database, and calls the
// providers one case at a time. Never commit report.md when private cases were run: it quotes their answers.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"9itchi-ai-api/core"
	"9itchi-ai-api/eval"
	"9itchi-ai-api/repositories"
	"9itchi-ai-api/services"
	"9itchi-ai-api/utils"
)

func main() {
	only := flag.String("only", "", "run only the cases of this operation (match, draft, follow_up, parse, book)")
	out := flag.String("out", "eval/report.md", "where to write the report")
	flag.Parse()

	config := utils.LoadConfig()
	chain := services.NewProviderChain(config, core.DefaultProviders(), nil)
	if len(chain.Providers) == 0 {
		fmt.Fprintln(os.Stderr, "no AI provider key set (GEMINI_API_KEY, OPENAI_API_KEY): nothing to evaluate")
		os.Exit(2)
	}
	var exts []services.CVExtractor
	if config.LlamaAPIKey != "" {
		exts = append(exts, core.NewLlamaExtract(config.LlamaAPIKey, config.LlamaBaseURL, config.LlamaTier))
	}
	svc := services.NewAiService(repositories.NewAiRepository(), chain, exts...)

	cases, err := eval.Load("eval/cases", "eval/cases/private")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if *only != "" {
		kept := cases[:0]
		for _, c := range cases {
			if c.Op == *only {
				kept = append(kept, c)
			}
		}
		cases = kept
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	results := eval.Run(ctx, svc, cases)
	report := fmt.Sprintf("# AI evaluation · %s · providers %s\n\n%s", time.Now().Format("2006-01-02 15:04"), strings.Join(config.AIProviders, ","), eval.Report(results))
	fmt.Print(report)
	if err := os.WriteFile(*out, []byte(report), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	for _, r := range results {
		if !r.Passed() {
			os.Exit(1)
		}
	}
}
