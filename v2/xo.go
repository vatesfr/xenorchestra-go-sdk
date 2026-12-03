/*
See the documentation in the /docs/v2 or README.md file for more information
about the v2 design choices, how to add new services, etc.
*/
package v2

import (
	"sync"

	"github.com/subosito/gotenv"
	v1 "github.com/vatesfr/xenorchestra-go-sdk/client"
	"github.com/vatesfr/xenorchestra-go-sdk/internal/common/logger"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/config"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/host"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/jsonrpc"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/library"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/network"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/pbd"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/pool"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/sr"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/task"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/template"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/user"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/vbd"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/vdi"
	"github.com/vatesfr/xenorchestra-go-sdk/pkg/services/vm"
	"github.com/vatesfr/xenorchestra-go-sdk/v2/client"
	"go.uber.org/zap"
)

type XOClient struct {
	vmService       library.VM
	taskService     library.Task
	poolService     library.Pool
	hostService     library.Host
	vdiService      library.VDI
	vbdService      library.VBD
	pbdService      library.PBD
	srService       library.SR
	networkService  library.Network
	templateService library.Template
	userService     library.User
	// We can provide access to the v1 client directly, allowing users to:
	// 1. Access v1 functionality without initializing a separate client
	// 2. Use v2 features while maintaining backward compatibility
	// 3. Gradually migrate from v1 to v2 without managing multiple clients
	// The v1 client is created lazily on first access to V1Client() or when
	// JSON-RPC calls are made. This allows v2 client creation without requiring
	// an active XOA connection at initialization time.
	// This also avoid to open a websocket connection if the user only uses REST API.
	// v1Mu guards v1Client. The v1 client is opened on first use and released
	// by Close, after which the next use opens a new one.
	v1Mu     sync.Mutex
	v1Config v1.Config
	v1Client *v1.Client
	// Internal JSON-RPC service, we won't expose it to the user.
	// The purpose of this service is to provide a common interface for the
	// JSON-RPC calls, and to handle the errors and logging. When the REST
	// API will be fully released, this service will be removed. FYI, this
	// is only for methods that are not part of the v1 client.
	jsonrpcSvc library.JSONRPC
	restClient *client.Client
	log        *logger.Logger
}

// Added to load the .env file in the root of the project,
// to make it easier to test the SDK without having to set
// the environment variables in the machine. Not needed ?
func init() {
	_ = gotenv.Load()
}

func New(config *config.Config) (library.Library, error) {
	client, err := client.New(config)
	if err != nil {
		return nil, err
	}

	v1URL := config.Url
	if v1URL != "" {
		if v1URL[:4] == "http" {
			if v1URL[:5] == "https" {
				v1URL = "wss" + v1URL[5:]
			} else {
				v1URL = "ws" + v1URL[4:]
			}
		}
	}

	v1Config := v1.Config{
		Url:                v1URL,
		Username:           config.Username,
		Password:           config.Password,
		Token:              config.Token,
		InsecureSkipVerify: config.InsecureSkipVerify,
	}

	log, err := logger.New(config.Development, config.LogOutputPaths, config.LogErrorOutputPaths)
	if err != nil {
		return nil, err
	}

	taskService := task.New(client, log)
	poolService := pool.New(client, taskService, log)
	hostService := host.New(client, log)
	vdiService := vdi.New(client, taskService, log)
	vbdService := vbd.New(client, taskService, log)
	pbdService := pbd.New(client, taskService, log)
	srService := sr.New(client, taskService, log)
	networkService := network.New(client, taskService, poolService, log)
	templateService := template.New(client, log)
	userService := user.New(client, log)

	xoClient := &XOClient{
		vmService:       vm.New(client, taskService, poolService, log),
		taskService:     taskService,
		poolService:     poolService,
		hostService:     hostService,
		vdiService:      vdiService,
		vbdService:      vbdService,
		pbdService:      pbdService,
		srService:       srService,
		networkService:  networkService,
		templateService: templateService,
		userService:     userService,
		v1Config:        v1Config,
		restClient:      client,
		log:             log,
	}

	// Create a lazy JSONRPC service that will trigger v1Client creation on first call
	xoClient.jsonrpcSvc = jsonrpc.NewLazy(xoClient.initV1Client, log)

	return xoClient, nil
}

// initV1Client returns the shared v1 client, initializing it lazily and
// thread-safely. A shared client whose connection has ended (closed by a
// caller or by the server) is replaced by a new one. Initialization errors are
// not kept: the next call tries again, so a long-lived client recovers once
// XO is reachable.
func (c *XOClient) initV1Client() (*v1.Client, error) {
	c.v1Mu.Lock()
	defer c.v1Mu.Unlock()

	if c.v1Client != nil && !c.v1Client.IsClosed() {
		return c.v1Client, nil
	}
	c.v1Client = nil

	xoClient, err := v1.NewClient(c.v1Config)
	if err != nil {
		c.log.Error("Failed to initialize v1 client", zap.Error(err))
		return nil, err
	}
	c.v1Client = xoClient.(*v1.Client)
	return c.v1Client, nil
}

func (c *XOClient) VM() library.VM {
	return c.vmService
}

func (c *XOClient) Task() library.Task {
	return c.taskService
}

func (c *XOClient) Pool() library.Pool {
	return c.poolService
}

func (c *XOClient) Host() library.Host {
	return c.hostService
}

func (c *XOClient) VDI() library.VDI {
	return c.vdiService
}

func (c *XOClient) VBD() library.VBD {
	return c.vbdService
}

func (c *XOClient) PBD() library.PBD {
	return c.pbdService
}

func (c *XOClient) SR() library.SR {
	return c.srService
}

func (c *XOClient) Network() library.Network {
	return c.networkService
}

func (c *XOClient) Template() library.Template {
	return c.templateService
}

func (c *XOClient) User() library.User {
	return c.userService
}

// V1Client returns the shared v1 client, or nil if it cannot be initialized.
//
// Deprecated: use SharedV1Client, which reports initialization errors, or
// NewV1Client to get a client with its own lifecycle.
func (c *XOClient) V1Client() v1.XOClient {
	v1Client, err := c.SharedV1Client()
	if err != nil {
		return nil
	}
	return v1Client
}

// SharedV1Client implements library.Library. The returned client is shared by
// every caller: closing it closes it for all of them, and the next call opens a
// new one.
func (c *XOClient) SharedV1Client() (v1.XOClient, error) {
	v1Client, err := c.initV1Client()
	if err != nil {
		// Return an untyped nil so callers can compare the interface to nil.
		return nil, err
	}
	return v1Client, nil
}

// NewV1Client implements library.Library. The returned client is owned by the
// caller, who must Close it.
func (c *XOClient) NewV1Client() (v1.XOClient, error) {
	return v1.NewClient(c.v1Config)
}

// Close implements library.Library. It closes the v1 client if it was
// initialized and resets the lazy initialization, so the next v1 use opens a
// new connection. It also closes idle HTTP connections and flushes the logs.
func (c *XOClient) Close() error {
	// Only detach the shared client under the lock: closing it may wait for
	// the token revocation, which must not block other callers meanwhile.
	c.v1Mu.Lock()
	shared := c.v1Client
	c.v1Client = nil
	c.v1Mu.Unlock()

	var err error
	if shared != nil {
		err = shared.Close()
	}

	c.restClient.HttpClient.CloseIdleConnections()
	c.log.Sync()
	return err
}
