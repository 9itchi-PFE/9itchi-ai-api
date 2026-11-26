.PHONY: build test lint run docker eval

build:
	go build ./...

test:
	go test ./...

lint:
	golangci-lint run

run:
	go run main.go

docker:
	docker build -t 9itchi-ai-api .

# Asks the real providers every case of eval/cases (+ eval/cases/private); needs GEMINI_API_KEY and/or OPENAI_API_KEY.
eval:
	go run ./cmd/eval
