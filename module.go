package viammcpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.viam.com/rdk/logging"
	"go.viam.com/rdk/resource"
	generic "go.viam.com/rdk/services/generic"
)

var McpServer = resource.NewModel("erh", "viam-mcp-server", "mcp-server")

func init() {
	resource.RegisterService(generic.API, McpServer,
		resource.Registration[resource.Resource, *Config]{
			Constructor: newViamMcpServerMcpServer,
		},
	)
}

// Config lists the components the MCP server is allowed to control and the
// address the MCP HTTP endpoint binds to.
type Config struct {
	// Components are the short names of Viam components the server exposes
	// as MCP tool targets. Each must exist on the machine and will be added
	// as a required dependency.
	Components []string `json:"components"`

	// Address the MCP server listens on. Defaults to ":8765".
	Address string `json:"address,omitempty"`

	// TLSCertFile is the path to a PEM-encoded certificate. When set together
	// with TLSKeyFile the server serves HTTPS.
	TLSCertFile string `json:"tls_cert_file,omitempty"`

	// TLSKeyFile is the path to the PEM-encoded private key matching TLSCertFile.
	TLSKeyFile string `json:"tls_key_file,omitempty"`

	// UseSelfSignedCerts makes the server generate an in-memory self-signed
	// certificate at startup and serve HTTPS with it. Ignored when
	// TLSCertFile / TLSKeyFile are set.
	UseSelfSignedCerts bool `json:"use_self_signed_certs,omitempty"`
}

func (cfg *Config) Validate(path string) ([]string, []string, error) {
	if len(cfg.Components) == 0 {
		return nil, nil, fmt.Errorf("%s: 'components' must list at least one component", path)
	}
	if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
		return nil, nil, fmt.Errorf("%s: 'tls_cert_file' and 'tls_key_file' must both be set or both empty", path)
	}
	return cfg.Components, nil, nil
}

type viamMcpServerMcpServer struct {
	resource.AlwaysRebuild

	name   resource.Name
	logger logging.Logger
	cfg    *Config

	components map[string]resource.Resource

	httpServer *http.Server
	wg         sync.WaitGroup

	cancelCtx  context.Context
	cancelFunc func()
}

func newViamMcpServerMcpServer(ctx context.Context, deps resource.Dependencies, rawConf resource.Config, logger logging.Logger) (resource.Resource, error) {
	conf, err := resource.NativeConfig[*Config](rawConf)
	if err != nil {
		return nil, err
	}
	return NewMcpServer(ctx, deps, rawConf.ResourceName(), conf, logger)
}

func NewMcpServer(ctx context.Context, deps resource.Dependencies, name resource.Name, conf *Config, logger logging.Logger) (resource.Resource, error) {
	cancelCtx, cancelFunc := context.WithCancel(context.Background())

	components := map[string]resource.Resource{}
	for _, wanted := range conf.Components {
		r, err := lookupByShortName(deps, wanted)
		if err != nil {
			cancelFunc()
			return nil, err
		}
		components[wanted] = r
	}

	addr := conf.Address
	if addr == "" {
		addr = ":8765"
	}

	s := &viamMcpServerMcpServer{
		name:       name,
		logger:     logger,
		cfg:        conf,
		components: components,
		cancelCtx:  cancelCtx,
		cancelFunc: cancelFunc,
	}

	mcpSrv := mcp.NewServer(&mcp.Implementation{
		Name:    "viam-mcp-server",
		Version: "0.1.0",
	}, nil)
	s.registerTools(mcpSrv)
	for n, r := range components {
		registerComponentTools(mcpSrv, n, r)
	}

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return mcpSrv
	}, nil)

	s.httpServer = &http.Server{Addr: addr, Handler: handler}

	useFileTLS := conf.TLSCertFile != "" && conf.TLSKeyFile != ""
	certFile, keyFile := conf.TLSCertFile, conf.TLSKeyFile

	useSelfSigned := !useFileTLS && conf.UseSelfSignedCerts
	if useSelfSigned {
		cert, err := generateSelfSignedCert()
		if err != nil {
			cancelFunc()
			return nil, fmt.Errorf("generating self-signed cert: %w", err)
		}
		s.httpServer.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}}
	}

	useTLS := useFileTLS || useSelfSigned

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		scheme := "http"
		if useTLS {
			scheme = "https"
		}
		logger.Infof("mcp server listening on %s://%s", scheme, addr)
		var err error
		switch {
		case useFileTLS:
			err = s.httpServer.ListenAndServeTLS(certFile, keyFile)
		case useSelfSigned:
			err = s.httpServer.ListenAndServeTLS("", "")
		default:
			err = s.httpServer.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Errorf("mcp server error: %v", err)
		}
	}()

	return s, nil
}

func generateSelfSignedCert() (tls.Certificate, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return tls.Certificate{}, err
	}

	now := time.Now()
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "viam-mcp-server"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return tls.X509KeyPair(certPEM, keyPEM)
}

func lookupByShortName(deps resource.Dependencies, shortName string) (resource.Resource, error) {
	for n, r := range deps {
		if n.Name == shortName {
			return r, nil
		}
	}
	return nil, fmt.Errorf("component %q not found in dependencies", shortName)
}

type listComponentsOutput struct {
	Components []string `json:"components" jsonschema:"Names of components this server can control"`
}

type doCommandInput struct {
	Component string                 `json:"component" jsonschema:"Name of the configured component"`
	Command   map[string]interface{} `json:"command" jsonschema:"Command payload passed to the component's DoCommand"`
}

type doCommandOutput struct {
	Result map[string]interface{} `json:"result"`
}

func (s *viamMcpServerMcpServer) registerTools(srv *mcp.Server) {
	names := make([]string, 0, len(s.components))
	for n := range s.components {
		names = append(names, n)
	}

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_components",
		Description: "Lists the Viam components this server controls",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listComponentsOutput, error) {
		return nil, listComponentsOutput{Components: names}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "do_command",
		Description: "Sends a DoCommand to one of the configured Viam components",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in doCommandInput) (*mcp.CallToolResult, doCommandOutput, error) {
		r, ok := s.components[in.Component]
		if !ok {
			return nil, doCommandOutput{}, fmt.Errorf("component %q not configured", in.Component)
		}
		res, err := r.DoCommand(ctx, in.Command)
		if err != nil {
			return nil, doCommandOutput{}, err
		}
		return nil, doCommandOutput{Result: res}, nil
	})
}

func (s *viamMcpServerMcpServer) Name() resource.Name { return s.name }

func (s *viamMcpServerMcpServer) DoCommand(ctx context.Context, cmd map[string]interface{}) (map[string]interface{}, error) {
	return nil, fmt.Errorf("not implemented")
}

func (s *viamMcpServerMcpServer) Status(ctx context.Context) (map[string]interface{}, error) {
	return map[string]interface{}{
		"address":    s.httpServer.Addr,
		"components": s.cfg.Components,
	}, nil
}

func (s *viamMcpServerMcpServer) Close(ctx context.Context) error {
	s.cancelFunc()
	if s.httpServer != nil {
		_ = s.httpServer.Shutdown(ctx)
	}
	s.wg.Wait()
	return nil
}
