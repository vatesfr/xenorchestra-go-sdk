// Package user implements the user service (REST resource "users"). User
// ids are strings: either a real user UUID or the "me" alias, which the API
// resolves to the currently authenticated user.
package user

import (
	"context"

	"github.com/vatesfr/xenorchestra-go-sdk/internal/common/core"
	"github.com/vatesfr/xenorchestra-go-sdk/internal/common/logger"
	"github.com/vatesfr/xenorchestra-go-sdk/internal/tasker"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/apierror"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/payloads"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/library"
	"github.com/vatesfr/xenorchestra-go-sdk/v2/client"
	"go.uber.org/zap"
)

type Service struct {
	client *client.Client
	log    *logger.Logger
}

// New returns a library.User implementation backed by the REST API.
func New(client *client.Client, log *logger.Logger) library.User {
	return &Service{
		client: client,
		log:    log,
	}
}

// GetCurrent returns the profile of the currently authenticated user.
func (s *Service) GetCurrent(ctx context.Context) (*payloads.User, error) {
	return s.Get(ctx, "me")
}

// myTokensPath is the path of the current user's authentication tokens.
func myTokensPath() string {
	return core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).
		IDString("me").Resource("authentication_tokens").Build()
}

// GetMyAuthenticationTokens returns the current user's authentication tokens
// with their expiration dates.
func (s *Service) GetMyAuthenticationTokens(
	ctx context.Context, limit int, filter string,
) ([]*payloads.UserAuthenticationToken, error) {
	path := myTokensPath()
	params := make(map[string]any)
	if limit > 0 {
		params["limit"] = limit
	}
	if filter != "" {
		params["filter"] = filter
	}
	var result []*payloads.UserAuthenticationToken
	if err := client.TypedGet(ctx, s.client, path, params, &result); err != nil {
		s.log.Error("Failed to get current user authentication tokens", zap.Error(err))
		return nil, err
	}
	return result, nil
}

// CreateAuthenticationToken creates a new token for the current user and
// returns it, including the secret in .ID.
func (s *Service) CreateAuthenticationToken(
	ctx context.Context, req payloads.CreateAuthTokenRequest,
) (*payloads.UserAuthenticationToken, error) {
	path := myTokensPath()
	var result payloads.CreateAuthTokenResponse
	if err := client.TypedPost(ctx, s.client, path, req, &result); err != nil {
		s.log.Error("Failed to create authentication token", zap.Error(err))
		return nil, err
	}
	return &result.Token, nil
}

// Create creates a user and returns its id.
func (s *Service) Create(ctx context.Context, req payloads.CreateUserRequest) (string, error) {
	path := core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).Build()
	var result payloads.CreateUserResponse
	if err := client.TypedPost(ctx, s.client, path, req, &result); err != nil {
		s.log.Error("Failed to create user", zap.String("name", req.Name), zap.Error(err))
		return "", err
	}
	return result.ID, nil
}

// Get retrieves a user by id (a user UUID or the "me" alias).
func (s *Service) Get(ctx context.Context, id string) (*payloads.User, error) {
	if id == "" {
		return nil, apierror.ErrEmptyID
	}
	path := core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).IDString(id).Build()
	var result payloads.User
	if err := client.TypedGet(ctx, s.client, path, core.EmptyParams, &result); err != nil {
		s.log.Error("Failed to get user by ID", zap.String("userID", id), zap.Error(err))
		return nil, err
	}
	return &result, nil
}

// GetAll retrieves users with configurable limit and filtering.
func (s *Service) GetAll(ctx context.Context, limit int, filter string) ([]*payloads.User, error) {
	path := core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).Build()
	params := make(map[string]any)
	if limit > 0 {
		params["limit"] = limit
	}
	// Get all fields to retrieve complete user objects.
	params["fields"] = "*"
	if filter != "" {
		params["filter"] = filter
	}
	var result []*payloads.User
	if err := client.TypedGet(ctx, s.client, path, params, &result); err != nil {
		s.log.Error("Failed to get all users", zap.Error(err))
		return nil, err
	}
	return result, nil
}

// Update modifies a user. Only the fields set in req are changed.
func (s *Service) Update(ctx context.Context, id string, req payloads.UpdateUserRequest) error {
	if id == "" {
		return apierror.ErrEmptyID
	}
	path := core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).IDString(id).Build()
	var result struct{}
	if err := client.TypedPatch(ctx, s.client, path, req, &result); err != nil {
		s.log.Error("Failed to update user", zap.String("userID", id), zap.Error(err))
		return err
	}
	return nil
}

// Delete removes a user.
func (s *Service) Delete(ctx context.Context, id string) error {
	if id == "" {
		return apierror.ErrEmptyID
	}
	path := core.NewPathBuilder().Resource(payloads.ResourceTypeUser.Path()).IDString(id).Build()
	var result struct{}
	if err := client.TypedDelete(ctx, s.client, path, core.EmptyParams, &result); err != nil {
		s.log.Error("Failed to delete user", zap.String("userID", id), zap.Error(err))
		return err
	}
	return nil
}

// GetTasks retrieves the tasks associated with a user, with optional limit
// and filtering.
func (s *Service) GetTasks(ctx context.Context, id string, limit int, filter string) ([]*payloads.Task, error) {
	return tasker.GetTasksS(ctx, s.client, s.log, payloads.ResourceTypeUser, id, limit, filter)
}
