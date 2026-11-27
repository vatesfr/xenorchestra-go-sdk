# V1 Client Access - Lazy Initialization

We can provide access to the v1 client directly, allowing users to:
	1. Access v1 functionality without initializing a separate client
	2. Use v2 features while maintaining backward compatibility
	3. Gradually migrate from v1 to v2 without managing multiple clients

## Overview

The v2 SDK client can now be created without requiring an active Xen Orchestra connection. 
The v1 client is initialized lazily on first access, either via:
1. Calling `SharedV1Client()` directly
2. Making a JSON-RPC call through the internal service

This allows v2 client creation without requiring an active XOA connection at initialization time.
This also avoid to open a websocket connection if the user only uses REST API.

## Shared or owned v1 client

The v2 client offers two ways to get a v1 client, depending on who owns it:

| Method | Owner | Lifecycle |
|---|---|---|
| `SharedV1Client()` | the v2 client | Opened on first use and shared by all callers. Closing it, directly or with the v2 client `Close`, closes it **for every caller**: their in-flight and later calls on it fail, and the next `SharedV1Client()` call opens a new one. Same when the server closes the connection. |
| `NewV1Client()` | the caller | A new connection on every call, not tracked by the v2 client. The caller **must** `Close` it. |

A caller keeping a v1 client can check `IsClosed()` to know whether its
connection has ended; for the shared client, calling `SharedV1Client()` again
returns a new one.

`V1Client()` is deprecated: it returns the shared client but hides initialization
errors (it returns `nil`). Use `SharedV1Client()` instead.

Use `SharedV1Client()` for a long-lived v2 client used by many goroutines, and
`NewV1Client()` for short-lived work (a request, a reconcile loop iteration...)
that should release its connection when done.

## Call Timing

```
Timeline of Execution:

1. v2.New(config) called
   ├─> Creates v2.XOClient{} with REST (v2) services
   ├─> Prepares v1Config for later use
   ├─> Creates jsonrpc.LazyService with factory=initV1Client
   └─> Returns immediately - NO v1 connection attempt yet!

2. User calls: xoClient.SharedV1Client()
   ├─> Calls initV1Client() (first time)
   ├─> Takes the v1 mutex, no cached client yet
   ├─> v1.NewClient(v1Config) executed
   │   ├─> Tries WebSocket connection to XOA
   │   ├─> Succeeds → v1Client cached
   │   └─> Fails → nothing cached, the next call tries again
   └─> Returns the client, or the error if the connection failed

3. User calls: xoClient.SharedV1Client() again
   ├─> Calls initV1Client()
   ├─> Cached client found under the mutex
   ├─> Returns cached v1Client immediately
   └─> No new connection attempt!

4. User calls: jsonrpcSvc.Call(method, params, &result)
   ├─> LazyService.Call() method invoked
   ├─> Calls xoClient.initV1Client() (on every call)
   │   └─> Reuses v1Client if already initialized
   │   └─> Or creates it for the first time
   ├─> If initialization failed: returns error
   └─> If successful: proceeds with JSON-RPC call

5. User calls: xoClient.Close()
   ├─> Detaches the cached v1Client under the mutex
   ├─> Closes it outside the mutex (revoking the token it created for
   │   username/password authentication), so concurrent callers are
   │   not blocked meanwhile
   └─> Next SharedV1Client() or JSON-RPC call opens a new connection (step 2)

6. The shared v1Client is closed by a caller, or its connection is
   closed by the server
   ├─> Next SharedV1Client() or JSON-RPC call sees v1Client.IsClosed()
   ├─> Drops the closed client
   └─> Opens a new connection (step 2)
```

## Code Locations
- **v2/xo.go**: XOClient with lazy v1 initialization
  - `New()` - creates XOClient without initializing v1
  - `initV1Client()` - lazy factory for v1 client (mutex guarded)
  - `SharedV1Client()` - getter that triggers lazy init of the shared client
  - `NewV1Client()` - opens a new v1 client owned by the caller
  - `V1Client()` - deprecated, same as `SharedV1Client()` without the error
  - `Close()` - releases the v1 client and resets the lazy init

- **pkg/services/jsonrpc/service.go**: JSONRPC service implementations
  - `Service` - standard service with eager client
  - `LazyService` - embeds Service, gets the client from the factory on each call
  - `NewLazy()` - creates LazyService with factory function

## Implementation Benefits

✅ **Non-blocking client creation**: v2 client ready immediately, no network calls at init time  
✅ **No more unused websocket**: This avoid to open a websocket connection if the user only uses REST API.  
✅ **Backward compatible**: Existing v1 client functionality unchanged, still accessible  
✅ **Thread-safe**: a mutex guards initialization, all goroutines share same instance  
✅ **Reopenable**: Close releases the v1 connection, the next use reopens it  

## Usage Patterns

```go
// Pattern 1: Create v2 client (v1 NOT initialized)
cfg := &config.Config{
    Url:   "http://xoa:80",
    Token: "token123",
}
xoClient, err := v2.New(cfg)
if err != nil {
    panic(err)
}
// At this point:
// - REST v2 services ready immediately
// - v1 client NOT created yet
// - No network connection to XOA required


// Pattern 2: Shared v1 client (triggers lazy init)
v1, err := xoClient.SharedV1Client()
if err != nil {
    log.Printf("v1 client failed to initialize: %v", err)
    // only REST v2 services are available
} else {
    // Use v1 client for features not yet in v2. Closing it would close it
    // for every caller, prefer NewV1Client for a client of your own.
    user, err := v1.GetUser(client.User{Email: "golang-client-test"})
}

// Pattern 3: Owned v1 client, for short-lived work
v1, err := xoClient.NewV1Client()
if err != nil {
    return err
}
defer v1.Close()
// The connection is released when done, without affecting the shared client.

// Pattern 4: Release resources
defer xoClient.Close()
// Close closes the shared v1 websocket connection if it was initialized
// (revoking the token it created for username/password authentication) and
// resets the lazy initialization. The v2 client remains usable: the next
// SharedV1Client() or JSON-RPC call opens a new connection. A shared v1 client
// obtained before Close is closed, call SharedV1Client() again to get the new
// one. Clients created by NewV1Client are not affected.

```
