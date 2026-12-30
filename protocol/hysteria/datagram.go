package hysteria

import (
	"context"
	"net"
	"net/http"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/common/tls"
	qtls "github.com/sagernet/sing-quic"
)

// Hysteria v1 peers use the advertised DATAGRAM frame size to decide when
// to fragment UDP messages. Larger frames may never fit a QUIC packet.
// sing-quic shares its config across dials, so cap a per-connection copy.
func datagramConfig(config *quic.Config) *quic.Config {
	const maxFrameSize = 1200
	if config == nil {
		return &quic.Config{MaxDatagramFrameSize: maxFrameSize}
	}
	config = config.Clone()
	if config.MaxDatagramFrameSize == 0 || config.MaxDatagramFrameSize > maxFrameSize {
		config.MaxDatagramFrameSize = maxFrameSize
	}
	return config
}

var (
	_ qtls.Config       = (*clientTLSConfig)(nil)
	_ qtls.ServerConfig = (*serverTLSConfig)(nil)
)

type clientTLSConfig struct {
	tls.Config
}

func (c *clientTLSConfig) Dial(ctx context.Context, conn net.Conn, config *quic.Config) (*quic.Conn, error) {
	config = datagramConfig(config)
	// Preserve custom handshakes (including ECH). qtls.Dial has already
	// prepared the socket and applied the handshake timeout.
	if custom, ok := c.Config.(qtls.Config); ok {
		return custom.Dial(ctx, conn, config)
	}
	stdConfig, err := c.STDConfig()
	if err != nil {
		return nil, err
	}
	return quic.DialConn(ctx, conn, stdConfig, config)
}

func (c *clientTLSConfig) DialEarly(ctx context.Context, conn net.Conn, config *quic.Config) (*quic.Conn, error) {
	return qtls.DialEarly(ctx, conn, c.Config, datagramConfig(config))
}

type serverTLSConfig struct {
	tls.ServerConfig
}

func (c *serverTLSConfig) Listen(conn net.PacketConn, config *quic.Config) (qtls.Listener, error) {
	return qtls.Listen(conn, c.ServerConfig, datagramConfig(config))
}

func (c *serverTLSConfig) ListenEarly(conn net.PacketConn, config *quic.Config) (qtls.EarlyListener, error) {
	return qtls.ListenEarly(conn, c.ServerConfig, datagramConfig(config))
}

// The qtls interfaces also cover HTTP/3. Hysteria v1 uses raw QUIC only.
func (*serverTLSConfig) ConfigureHTTP3() {}

func (*clientTLSConfig) CreateTransport(net.Conn, **quic.Conn, *quic.Config) http.RoundTripper {
	return unsupportedHTTP3{}
}

func (*clientTLSConfig) CreatePacketTransport(net.PacketConn, net.Addr, **quic.Conn, *quic.Config) http.RoundTripper {
	return unsupportedHTTP3{}
}

type unsupportedHTTP3 struct{}

func (unsupportedHTTP3) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, http.ErrNotSupported
}
