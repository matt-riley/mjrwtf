package url

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
)

// Base62 character set for short code generation
const base62Chars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

var (
	// ErrMaxRetriesExceeded is returned when collision resolution fails after maximum retries
	ErrMaxRetriesExceeded = errors.New("maximum retries exceeded for short code generation")

	// ErrInvalidCodeLength is returned when code length is invalid
	ErrInvalidCodeLength = errors.New("code length must be between 3 and 20 characters")
)

// Generator generates short codes for URLs
type Generator struct {
	codeLength int
	maxRetries int
	repository Repository
	candidate  func() (string, error)
}

// GeneratorConfig holds configuration for the Generator
type GeneratorConfig struct {
	// Candidate optionally supplies the next short code. Defaults to random base62.
	Candidate func() (string, error)
	// CodeLength is the length of generated short codes (default: 6)
	CodeLength int
	// MaxRetries is the maximum number of retry attempts for collision resolution (default: 3)
	MaxRetries int
}

// DefaultGeneratorConfig returns the default configuration
func DefaultGeneratorConfig() GeneratorConfig {
	return GeneratorConfig{
		CodeLength: 6,
		MaxRetries: 3,
	}
}

// NewGenerator creates a new Generator with the given repository and config
func NewGenerator(repo Repository, config GeneratorConfig) (*Generator, error) {
	if config.CodeLength < 3 || config.CodeLength > 20 {
		return nil, ErrInvalidCodeLength
	}

	if config.MaxRetries < 1 {
		config.MaxRetries = 1
	}

	return &Generator{
		codeLength: config.CodeLength,
		maxRetries: config.MaxRetries,
		repository: repo,
		candidate:  config.Candidate,
	}, nil
}

// GenerateShortCode generates a random base62 short code
func (g *Generator) GenerateShortCode() (string, error) {
	code := make([]byte, g.codeLength)
	charsetLen := big.NewInt(int64(len(base62Chars)))

	for i := 0; i < g.codeLength; i++ {
		// Use crypto/rand for cryptographically secure random number generation
		randomIndex, err := rand.Int(rand.Reader, charsetLen)
		if err != nil {
			return "", err
		}
		code[i] = base62Chars[randomIndex.Int64()]
	}

	return string(code), nil
}

// reservedShortCode mirrors the top-level routes in the HTTP server.
func reservedShortCode(code string) bool {
	switch code {
	case "health", "ready", "metrics", "create", "login", "logout", "dashboard", "api", "assets":
		return true
	default:
		return false
	}
}

// allocate shares one attempt budget across reserved names, existing codes and insert conflicts.
func (g *Generator) allocate(ctx context.Context, insert func(string) error) (string, error) {
	generate := g.candidate
	if generate == nil {
		generate = g.GenerateShortCode
	}
	for attempt := 0; attempt < g.maxRetries; attempt++ {
		code, err := generate()
		if err != nil {
			return "", err
		}
		if reservedShortCode(code) {
			continue
		}
		_, err = g.repository.FindByShortCode(ctx, code)
		if err == nil {
			continue
		}
		if !errors.Is(err, ErrURLNotFound) {
			return "", err
		}
		if insert != nil {
			err = insert(code)
			if errors.Is(err, ErrDuplicateShortCode) {
				continue
			}
			if err != nil {
				return "", err
			}
		}
		return code, nil
	}
	return "", ErrMaxRetriesExceeded
}

// GenerateUniqueShortCode generates a unique short code with collision detection.
func (g *Generator) GenerateUniqueShortCode(ctx context.Context) (string, error) {
	return g.allocate(ctx, nil)
}

// ShortenURL creates a shortened URL with a unique short code.
func (g *Generator) ShortenURL(ctx context.Context, originalURL, createdBy string) (*URL, error) {
	if err := ValidateOriginalURL(originalURL); err != nil {
		return nil, err
	}
	var stored *URL
	_, err := g.allocate(ctx, func(code string) error {
		u, err := NewURL(code, originalURL, createdBy)
		if err != nil {
			return err
		}
		if err := g.repository.Create(ctx, u); err != nil {
			return err
		}
		stored = u
		return nil
	})
	return stored, err
}
