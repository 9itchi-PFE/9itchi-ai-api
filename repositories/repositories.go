package repositories

import (
	"context"

	"9itchi-ai-api/utils"
)

// Repositories holds every repository. This service is stateless and has no database.
type Repositories struct {
	Ai AiRepository
}

func InitRepositories(_ context.Context, _ utils.AppConfig) (*Repositories, error) {
	return &Repositories{
		Ai: NewAiRepository(),
	}, nil
}

func (r *Repositories) Close() {}
