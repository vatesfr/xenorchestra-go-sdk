package library

import (
	v1 "github.com/vatesfr/xenorchestra-go-sdk/client"
)

type Library interface {
	VM() VM
	Task() Task
	Pool() Pool
	Host() Host
	VDI() VDI
	VBD() VBD
	PBD() PBD
	SR() SR
	Network() Network
	Template() Template
	User() User
	// Added to provide access to the v1 client, allowing users to:
	// 1. Access v1 functionality without initializing a separate client
	// 2. Use v2 features while maintaining backward compatibility
	// 3. Gradually migrate from v1 to v2 without managing multiple clients
	//
	// Deprecated: use SharedV1Client, which reports initialization errors, or
	// NewV1Client to get a client with its own lifecycle.
	V1Client() v1.XOClient
	// SharedV1Client returns the v1 client shared by this v2 client, opening
	// it on first use. Closing it (directly or through the v2 client Close)
	// closes it for every caller: their in-flight and later calls on it fail,
	// and the next SharedV1Client call opens a new one. The same applies when
	// the server closes the connection.
	SharedV1Client() (v1.XOClient, error)
	// NewV1Client opens a new v1 client, independent from the shared one and
	// not tracked by the v2 client. The caller owns it and must Close it.
	NewV1Client() (v1.XOClient, error)
	// Close releases the resources held by the client: the v1 websocket
	// connection when it was initialized (revoking the token it created, if
	// any), idle HTTP connections, and buffered logs. The client remains usable
	// after Close: the shared v1 client is lazily reopened on next use. A
	// shared v1 client obtained before Close is closed and must be fetched
	// again. Clients created by NewV1Client are not affected.
	Close() error
}
