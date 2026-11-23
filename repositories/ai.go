package repositories

// AiRepository is the only layer that touches PostgreSQL for ai data.
// Use store.Conn(ctx), a context from QueryTimeout, and return MapError(err).
type AiRepository interface {
}

type aiRepository struct {
}

func NewAiRepository() AiRepository {
	return &aiRepository{}
}
