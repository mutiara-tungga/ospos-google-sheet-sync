package service

import (
	"context"
	"time"

	"golang-rest-api/internal/entities"
)

// UserRepository is the outbound persistence port.
type CreateUserRequest struct {
	User  entities.User
	Actor string
}

type UserRepository interface {
	Create(ctx context.Context, request CreateUserRequest) error
	GetByID(ctx context.Context, id string) (entities.User, error)
	GetByUsername(ctx context.Context, username string) (entities.User, error)
}

// PasswordHasher is the outbound password port.
type PasswordMatch struct {
	Password string
	Hash     string
}

type PasswordHasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Matches(ctx context.Context, match PasswordMatch) bool
}

// TokenIssuer is the outbound token port.
type TokenIssueRequest struct {
	UserID   string
	Username string
}

type TokenIssuer interface {
	Issue(ctx context.Context, request TokenIssueRequest) (TokenPair, error)
}

type TokenPair struct {
	AccessToken           string
	ExpiresAt             time.Time
	RefreshToken          string
	RefreshTokenExpiresAt time.Time
}
