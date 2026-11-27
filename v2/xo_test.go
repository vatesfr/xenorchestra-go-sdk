package v2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	gorillawebsocket "github.com/gorilla/websocket"
	"github.com/sourcegraph/jsonrpc2"
	"github.com/sourcegraph/jsonrpc2/websocket"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/config"
)

const (
	unreachableURL = "http://localhost:9999"
	testToken      = "test-token"
)

// fakeXO is a minimal XO JSON-RPC over websocket server. It accepts any
// sign in and answers "test.ping" with true.
type fakeXO struct {
	server       *httptest.Server
	connections  atomic.Int32
	disconnected chan struct{}

	// failedSignIns is the number of sign ins to reject before accepting.
	failedSignIns atomic.Int32
	// When set, token.delete signals tokenDeleteStarted then blocks until
	// releaseTokenDelete is closed.
	tokenDeleteStarted chan struct{}
	releaseTokenDelete chan struct{}
}

type fakeXOOption func(*fakeXO)

func withFailedSignIns(n int32) fakeXOOption {
	return func(f *fakeXO) { f.failedSignIns.Store(n) }
}

func withBlockingTokenDelete() fakeXOOption {
	return func(f *fakeXO) {
		f.tokenDeleteStarted = make(chan struct{}, 1)
		f.releaseTokenDelete = make(chan struct{})
	}
}

func newFakeXO(t *testing.T, opts ...fakeXOOption) *fakeXO {
	t.Helper()
	f := &fakeXO{disconnected: make(chan struct{}, 10)}
	for _, opt := range opts {
		opt(f)
	}
	upgrader := gorillawebsocket.Upgrader{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade failed: %v", err)
			return
		}
		f.connections.Add(1)
		conn := jsonrpc2.NewConn(context.Background(), websocket.NewObjectStream(ws),
			jsonrpc2.HandlerWithError(func(_ context.Context, _ *jsonrpc2.Conn, req *jsonrpc2.Request) (any, error) {
				switch req.Method {
				case "session.signIn":
					if f.failedSignIns.Add(-1) >= 0 {
						return nil, &jsonrpc2.Error{Code: 3, Message: "invalid credentials"}
					}
					return map[string]string{"id": "user-id"}, nil
				case "token.create":
					return "sdk-created-token", nil
				case "token.delete":
					if f.releaseTokenDelete != nil {
						f.tokenDeleteStarted <- struct{}{}
						<-f.releaseTokenDelete
					}
					return true, nil
				case "test.ping":
					return true, nil
				}
				return nil, &jsonrpc2.Error{Code: jsonrpc2.CodeMethodNotFound, Message: req.Method}
			}))
		<-conn.DisconnectNotify()
		f.disconnected <- struct{}{}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeXO) waitDisconnect(t *testing.T) {
	t.Helper()
	select {
	case <-f.disconnected:
	case <-time.After(5 * time.Second):
		t.Fatal("v1 websocket connection was not closed")
	}
}

func TestNewClientWithoutV1Connection(t *testing.T) {
	// Test that v2 client can be created without requiring a valid v1 XOA connection.
	// The v1 client should only be initialized on first use.
	// We use a token to avoid authentication at creation time.

	cfg := &config.Config{
		Url:   unreachableURL,
		Token: testToken,
	}

	// This should succeed even though the URL is unreachable
	// (Token prevents auth attempt)
	client, err := New(cfg)
	assert.NoError(t, err, "v2 client creation should not fail without reachable XOA")
	assert.NotNil(t, client)

	// Verify that the basic services are available
	assert.NotNil(t, client.VM())
	assert.NotNil(t, client.Task())
	assert.NotNil(t, client.Pool())
}

func TestV1ClientLazyInitialization(t *testing.T) {
	// Test that v1 client is initialized lazily on first access.

	cfg := &config.Config{
		Url:   unreachableURL,
		Token: testToken,
	}

	client, err := New(cfg)
	require.NoError(t, err)

	xoClient, ok := client.(*XOClient)
	require.True(t, ok, "client should be *XOClient")

	// At this point, v1Client should be nil
	assert.Nil(t, xoClient.v1Client, "v1Client should not be initialized yet")

	// Accessing V1Client() will trigger lazy initialization
	// This will fail because XOA is not reachable, but it demonstrates the lazy pattern
	v1Client := client.V1Client() //nolint:staticcheck // exercises the deprecated API
	// The call will return nil due to initialization error, but no panic should occur
	// In a real scenario with a valid XOA, this would return the initialized client
	assert.Nil(t, v1Client, "v1Client should be nil due to connection error")
	assert.Nil(t, xoClient.v1Client, "a failed initialization should not be kept")
}

func TestJSONRPCCallGoesThroughLazyV1Client(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	var result bool
	err = client.(*XOClient).jsonrpcSvc.Call("test.ping", map[string]any{}, &result)
	require.NoError(t, err)
	assert.True(t, result)
}

func TestCloseWithoutV1ClientDoesNotConnect(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	require.NoError(t, client.Close())
	require.NoError(t, client.Close(), "Close should be callable several times")
	assert.Zero(t, f.connections.Load(), "Close must not open a v1 connection")

	v1Client, err := client.SharedV1Client()
	require.NoError(t, err)
	assert.NotNil(t, v1Client, "v1 client should still be lazily initialized after Close")
	assert.EqualValues(t, 1, f.connections.Load())
}

func TestCloseReleasesAndReopensV1Client(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)
	jsonrpcSvc := client.(*XOClient).jsonrpcSvc

	var result bool
	require.NoError(t, jsonrpcSvc.Call("test.ping", map[string]any{}, &result))
	v1Client, err := client.SharedV1Client()
	require.NoError(t, err)
	require.NotNil(t, v1Client)
	assert.EqualValues(t, 1, f.connections.Load(), "v1 client should be shared")

	require.NoError(t, client.Close())
	f.waitDisconnect(t)

	result = false
	require.NoError(t, jsonrpcSvc.Call("test.ping", map[string]any{}, &result),
		"JSON-RPC calls should reopen the v1 client after Close")
	assert.True(t, result)
	assert.EqualValues(t, 2, f.connections.Load())

	require.NoError(t, client.Close())
	f.waitDisconnect(t)
}

func TestSharedV1ClientRetriesAfterInitializationError(t *testing.T) {
	f := newFakeXO(t, withFailedSignIns(1))

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	v1Client, err := client.SharedV1Client()
	require.Error(t, err, "the first sign in is rejected")
	assert.Nil(t, v1Client)
	f.waitDisconnect(t)

	// No Close needed: the next call tries again and recovers.
	v1Client, err = client.SharedV1Client()
	require.NoError(t, err, "a failed initialization should not be kept")
	assert.NotNil(t, v1Client)
	assert.EqualValues(t, 2, f.connections.Load())

	require.NoError(t, client.Close())
	f.waitDisconnect(t)
}

func TestCloseDoesNotBlockSharedV1ClientWhileRevokingToken(t *testing.T) {
	f := newFakeXO(t, withBlockingTokenDelete())

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)
	// Use username/password for the v1 client so that it creates a token,
	// revoked by Close.
	xoClient := client.(*XOClient)
	xoClient.v1Config.Token = ""
	xoClient.v1Config.Username = "user"
	xoClient.v1Config.Password = "pass"

	shared, err := client.SharedV1Client()
	require.NoError(t, err)

	closeErr := make(chan error, 1)
	go func() { closeErr <- client.Close() }()

	select {
	case <-f.tokenDeleteStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not revoke the token")
	}

	// Close is now blocked on token.delete: SharedV1Client must not wait for it.
	reopened := make(chan error, 1)
	go func() {
		v1Client, err := client.SharedV1Client()
		if err == nil && v1Client == shared {
			err = assert.AnError
		}
		reopened <- err
	}()
	select {
	case err := <-reopened:
		require.NoError(t, err, "SharedV1Client should open a new client")
	case <-time.After(5 * time.Second):
		t.Fatal("SharedV1Client is blocked by Close revoking the token")
	}

	close(f.releaseTokenDelete)
	require.NoError(t, <-closeErr)
	f.waitDisconnect(t)

	require.NoError(t, client.Close())
	f.waitDisconnect(t)
}

func TestNewV1ClientIsIndependentFromSharedClient(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	shared, err := client.SharedV1Client()
	require.NoError(t, err)

	owned, err := client.NewV1Client()
	require.NoError(t, err)
	assert.NotSame(t, shared, owned, "NewV1Client should open a new client")
	assert.EqualValues(t, 2, f.connections.Load())

	// Closing the owned client must not affect the shared one.
	require.NoError(t, owned.Close())
	f.waitDisconnect(t)

	sharedAgain, err := client.SharedV1Client()
	require.NoError(t, err)
	assert.Same(t, shared, sharedAgain, "the shared client should be unaffected")

	// Closing the v2 client releases the shared client only.
	require.NoError(t, client.Close())
	f.waitDisconnect(t)
	assert.EqualValues(t, 2, f.connections.Load())
}

func TestDeprecatedV1ClientReturnsSharedClient(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	shared, err := client.SharedV1Client()
	require.NoError(t, err)
	assert.Same(t, shared, client.V1Client()) //nolint:staticcheck // exercises the deprecated API
}

func TestNewV1ClientReturnsInitializationError(t *testing.T) {
	client, err := New(&config.Config{Url: unreachableURL, Token: testToken})
	require.NoError(t, err)

	v1Client, err := client.NewV1Client()
	assert.Error(t, err)
	assert.Nil(t, v1Client)
}

func TestSharedV1ClientIsReopenedAfterBeingClosed(t *testing.T) {
	f := newFakeXO(t)

	client, err := New(&config.Config{Url: f.server.URL, Token: testToken})
	require.NoError(t, err)

	shared, err := client.SharedV1Client()
	require.NoError(t, err)

	// Closing the shared client directly is allowed: the next call reopens it.
	require.NoError(t, shared.Close())
	f.waitDisconnect(t)

	reopened, err := client.SharedV1Client()
	require.NoError(t, err)
	assert.NotSame(t, shared, reopened, "a closed shared client should be replaced")
	assert.EqualValues(t, 2, f.connections.Load())

	var result bool
	require.NoError(t, client.(*XOClient).jsonrpcSvc.Call("test.ping", map[string]any{}, &result),
		"JSON-RPC calls should use the reopened client")
	assert.EqualValues(t, 2, f.connections.Load())

	require.NoError(t, client.Close())
	f.waitDisconnect(t)
}
