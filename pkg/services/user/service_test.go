package user

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vatesfr/xenorchestra-go-sdk/internal/common/logger"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/apierror"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/payloads"
	"github.com/vatesfr/xenorchestra-go-sdk/v2/client"
)

const (
	testUserID   = "3697f922-5c92-47df-94a9-5f7e2a10e2de"
	testName     = "ada"
	testPassword = "secret" //nolint:gosec // test value, no real secret
)

// request is what the test server saw for the last call.
type request struct {
	method string
	path   string
	query  url.Values
	body   map[string]any
}

// setup returns a Service whose server records the request and replies with
// status and the JSON encoding of reply (no body when reply is nil).
func setup(t *testing.T, status int, reply any) (*Service, *request) {
	t.Helper()
	got := &request{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.query = r.Method, r.URL.Path, r.URL.Query()
		_ = json.NewDecoder(r.Body).Decode(&got.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if reply != nil {
			_ = json.NewEncoder(w).Encode(reply)
		}
	}))
	t.Cleanup(server.Close)

	log, err := logger.New(false, []string{"stdout"}, []string{"stderr"})
	require.NoError(t, err)
	c := &client.Client{
		HttpClient: server.Client(),
		BaseURL:    &url.URL{Scheme: "http", Host: server.URL[7:], Path: "/rest/v0"},
		AuthToken:  "test-token",
	}
	return New(c, log).(*Service), got
}

func TestCreate(t *testing.T) {
	svc, got := setup(t, http.StatusCreated, map[string]string{"id": testUserID})

	id, err := svc.Create(t.Context(), payloads.CreateUserRequest{
		Name:       testName,
		Password:   testPassword,
		Permission: payloads.UserPermissionNone,
	})
	require.NoError(t, err)
	assert.Equal(t, testUserID, id)
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "/rest/v0/users", got.path)
	assert.Equal(t, map[string]any{"name": testName, "password": testPassword, "permission": "none"}, got.body)
}

func TestCreateError(t *testing.T) {
	svc, _ := setup(t, http.StatusUnprocessableEntity, map[string]string{"error": "invalid parameters"})

	id, err := svc.Create(t.Context(), payloads.CreateUserRequest{Name: testName})
	assert.Error(t, err)
	assert.Empty(t, id)
}

func TestGetCurrent(t *testing.T) {
	svc, got := setup(t, http.StatusOK, payloads.User{
		ID: testUserID, Email: "admin@admin.net", Permission: payloads.UserPermissionAdmin,
	})

	u, err := svc.GetCurrent(t.Context())
	require.NoError(t, err)
	assert.Equal(t, testUserID, u.ID)
	assert.Equal(t, "/rest/v0/users/me", got.path)
}

func TestGet(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		svc, got := setup(t, http.StatusOK, payloads.User{ID: testUserID})

		u, err := svc.Get(t.Context(), testUserID)
		require.NoError(t, err)
		assert.Equal(t, testUserID, u.ID)
		assert.Equal(t, "/rest/v0/users/"+testUserID, got.path)
	})

	t.Run("not found", func(t *testing.T) {
		svc, _ := setup(t, http.StatusNotFound, nil)

		u, err := svc.Get(t.Context(), testUserID)
		assert.Error(t, err)
		assert.Nil(t, u)
	})
}

func TestGetAll(t *testing.T) {
	t.Run("passes limit and filter", func(t *testing.T) {
		svc, got := setup(t, http.StatusOK, []payloads.User{{ID: testUserID}})

		users, err := svc.GetAll(t.Context(), 5, "permission:admin")
		require.NoError(t, err)
		require.Len(t, users, 1)
		assert.Equal(t, "/rest/v0/users", got.path)
		assert.Equal(t, "5", got.query.Get("limit"))
		assert.Equal(t, "permission:admin", got.query.Get("filter"))
		assert.Equal(t, "*", got.query.Get("fields"))
	})

	t.Run("omits zero limit and empty filter", func(t *testing.T) {
		svc, got := setup(t, http.StatusOK, []payloads.User{})

		_, err := svc.GetAll(t.Context(), 0, "")
		require.NoError(t, err)
		assert.False(t, got.query.Has("limit"))
		assert.False(t, got.query.Has("filter"))
	})
}

func TestGetMyAuthenticationTokens(t *testing.T) {
	svc, got := setup(t, http.StatusOK, []map[string]any{
		{"id": "tok", "user_id": testUserID, "expiration": 1807221599016},
	})

	tokens, err := svc.GetMyAuthenticationTokens(t.Context(), 2, "expiration:>0")
	require.NoError(t, err)
	require.Len(t, tokens, 1)
	assert.Equal(t, "tok", tokens[0].ID)
	assert.Equal(t, "/rest/v0/users/me/authentication_tokens", got.path)
	assert.Equal(t, "2", got.query.Get("limit"))
	assert.Equal(t, "expiration:>0", got.query.Get("filter"))
}

func TestCreateAuthenticationToken(t *testing.T) {
	svc, got := setup(t, http.StatusCreated, map[string]any{
		"token": map[string]any{"id": "secret", "user_id": testUserID, "expiration": 1807221599016},
	})

	tok, err := svc.CreateAuthenticationToken(t.Context(), payloads.CreateAuthTokenRequest{
		Description: "ci",
		ExpiresIn:   "1 hour",
	})
	require.NoError(t, err)
	assert.Equal(t, "secret", tok.ID)
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "/rest/v0/users/me/authentication_tokens", got.path)
	assert.Equal(t, map[string]any{"description": "ci", "expiresIn": "1 hour"}, got.body)
}

func TestUpdate(t *testing.T) {
	svc, got := setup(t, http.StatusNoContent, nil)

	firstname := "Ada"
	err := svc.Update(t.Context(), testUserID, payloads.UpdateUserRequest{Firstname: &firstname})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPatch, got.method)
	assert.Equal(t, "/rest/v0/users/"+testUserID, got.path)
	assert.Equal(t, map[string]any{"firstname": "Ada"}, got.body)
}

func TestDelete(t *testing.T) {
	svc, got := setup(t, http.StatusNoContent, nil)

	require.NoError(t, svc.Delete(t.Context(), testUserID))
	assert.Equal(t, http.MethodDelete, got.method)
	assert.Equal(t, "/rest/v0/users/"+testUserID, got.path)
}

func TestEmptyIDIsRejected(t *testing.T) {
	svc, got := setup(t, http.StatusOK, nil)

	_, err := svc.Get(t.Context(), "")
	require.ErrorIs(t, err, apierror.ErrEmptyID)
	require.ErrorIs(t, svc.Update(t.Context(), "", payloads.UpdateUserRequest{}), apierror.ErrEmptyID)
	require.ErrorIs(t, svc.Delete(t.Context(), ""), apierror.ErrEmptyID)
	assert.Empty(t, got.method, "no request should reach the server")
}
