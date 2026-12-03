package library

import (
	"context"

	"github.com/vatesfr/xenorchestra-go-sdk/pkg/payloads"
)

//go:generate go run go.uber.org/mock/mockgen --build_flags=--mod=mod --destination mock/user.go . User
type User interface {
	// GetCurrent returns the profile of the user the client is
	// authenticated as (GET /users/me).
	GetCurrent(ctx context.Context) (*payloads.User, error)

	// GetMyAuthenticationTokens returns the authentication tokens of the
	// current user with their expiration dates
	// (GET /users/me/authentication_tokens).
	//
	// Parameters:
	//   - limit: maximum number of tokens to return (0 for no limit)
	//   - filter: token filter string, e.g. "expiration:>1757371582496"
	//     (empty for no filter)
	GetMyAuthenticationTokens(ctx context.Context, limit int, filter string) ([]*payloads.UserAuthenticationToken, error)

	// CreateAuthenticationToken creates a new token for the current user
	// (POST /users/me/authentication_tokens) and returns it, including the
	// secret in UserAuthenticationToken.ID.
	//
	// If req.Client is set and a valid token already exists for that client
	// ID, XO updates that token (same ID, new description and expiration)
	// instead of creating a new one. With ExpiresIn "1 minute" (the minimum),
	// this is the way to expire a token early.
	CreateAuthenticationToken(
		ctx context.Context, req payloads.CreateAuthTokenRequest,
	) (*payloads.UserAuthenticationToken, error)

	// Create creates a user (POST /users) and returns its id.
	Create(ctx context.Context, req payloads.CreateUserRequest) (string, error)

	// Get retrieves a user by id (GET /users/{id}). id is a user UUID or
	// the "me" alias.
	Get(ctx context.Context, id string) (*payloads.User, error)

	// GetAll retrieves users with configurable limit and filtering
	// (GET /users).
	//
	// Parameters:
	//   - limit: maximum number of users to return (0 for no limit)
	//   - filter: user filter string, e.g. "permission:none" (empty for no
	//     filter)
	GetAll(ctx context.Context, limit int, filter string) ([]*payloads.User, error)

	// Update modifies a user (PATCH /users/{id}). Only the fields set in
	// req are changed.
	Update(ctx context.Context, id string, req payloads.UpdateUserRequest) error

	// Delete removes a user (DELETE /users/{id}).
	Delete(ctx context.Context, id string) error

	// Taskable is addressed by the user id (a user UUID or the "me" alias).
	Taskable[string]
}
