package service

import "github.com/google/uuid"

type Service struct {
	users     UserRepository
	passwords PasswordHasher
	tokens    TokenIssuer
	newID     func() string
}

type Dependencies struct {
	Users     UserRepository
	Passwords PasswordHasher
	Tokens    TokenIssuer
}

func NewService(dependencies Dependencies) *Service {
	return &Service{
		users:     dependencies.Users,
		passwords: dependencies.Passwords,
		tokens:    dependencies.Tokens,
		newID:     uuid.NewString,
	}
}
