package vless

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-vmess/vless"
	"github.com/sagernet/sing/common/logger"
)

// Run with and without the optional transport implementations. A conflict
// must fail before allocating an engine, resolving a detour or dialing a peer.
func TestBrowserVisionTransportConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name      string
		transport *option.V2RayTransportOptions
		want      string
	}{
		{"http", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeHTTP}, "http"},
		{"ws", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeWebsocket}, "ws"},
		{"ws-early", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeWebsocket, WebsocketOptions: option.V2RayWebsocketOptions{MaxEarlyData: 128}}, "ws"},
		{"grpc", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeGRPC}, "grpc"},
		{"grpc-lite", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeGRPC, GRPCOptions: option.V2RayGRPCOptions{ForceLite: true}}, "grpc"},
		{"quic", &option.V2RayTransportOptions{Type: C.V2RayTransportTypeQUIC}, "quic"},
		{"unknown", &option.V2RayTransportOptions{Type: "future-stream"}, "future-stream"},
		{"empty-block", &option.V2RayTransportOptions{}, "transport type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertVisionRejected(t, tc.transport, &option.InboundTLSOptions{Enabled: true}, &option.OutboundTLSOptions{Enabled: true}, tc.want)
		})
	}
	for _, mode := range []string{"auto", "packet-up", "stream-up", "stream-one"} {
		t.Run("xhttp/"+mode, func(t *testing.T) {
			transport := &option.V2RayTransportOptions{Type: C.V2RayTransportTypeXHTTP}
			transport.XHTTPOptions.Mode = mode
			for _, browser := range []bool{false, true} {
				transport.XHTTPOptions.Browser = browser
				assertVisionRejected(t, transport, &option.InboundTLSOptions{Enabled: true}, &option.OutboundTLSOptions{Enabled: true}, "xhttp")
			}
		})
	}
}

func assertVisionRejected(t *testing.T, transport *option.V2RayTransportOptions, server *option.InboundTLSOptions, client *option.OutboundTLSOptions, want string) {
	t.Helper()
	in := option.VLESSInboundOptions{
		Transport: transport,
		Users:     []option.VLESSUser{{UUID: "first"}, {UUID: "second", Flow: vless.FlowVision}},
	}
	in.TLS = server
	inbound, err := NewInbound(t.Context(), nil, logger.NOP(), "in", in)
	if inbound != nil || err == nil || !strings.Contains(err.Error(), "users[1].flow") || !strings.Contains(err.Error(), vless.FlowVision) || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected indexed Vision conflict (%s), got %v", want, err)
	}
	out := option.VLESSOutboundOptions{Flow: vless.FlowVision, Transport: transport}
	out.TLS = client
	for _, mux := range []bool{false, true} {
		out.Multiplex = &option.OutboundMultiplexOptions{Enabled: mux}
		outbound, err := NewOutbound(t.Context(), nil, logger.NOP(), "out", out)
		if outbound != nil || err == nil || !strings.Contains(err.Error(), vless.FlowVision) || !strings.Contains(err.Error(), want) {
			t.Fatalf("multiplex=%t: expected Vision conflict (%s), got %v", mux, want, err)
		}
	}
}

func TestVisionTLSAndMultiplex(t *testing.T) {
	for _, tr := range []*option.V2RayTransportOptions{nil, {Type: C.V2RayTransportTypeHTTPUpgrade}} {
		assertVisionRejected(t, tr, nil, nil, "tls.enabled")
		assertVisionRejected(t, tr, &option.InboundTLSOptions{}, &option.OutboundTLSOptions{}, "tls.enabled")
		assertVisionRejected(t, tr, &option.InboundTLSOptions{Enabled: true, KernelRx: true}, &option.OutboundTLSOptions{Enabled: true, KernelTx: true}, "kernel_")
		out := option.VLESSOutboundOptions{
			Flow: vless.FlowVision, Transport: tr,
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
		}
		out.TLS = &option.OutboundTLSOptions{Enabled: true, ServerName: "example.test"}
		for _, engine := range []string{C.TLSEngineApple, C.TLSEngineWindows} {
			out.TLS.Engine = engine
			if o, err := NewOutbound(t.Context(), nil, logger.NOP(), "out", out); o != nil || err == nil || !strings.Contains(err.Error(), vless.FlowVision) {
				t.Fatalf("expected unsupported TLS engine %s, got %v", engine, err)
			}
		}
		out.TLS.Engine = C.TLSEngineGo
		out.Multiplex = &option.OutboundMultiplexOptions{Enabled: true}
		if o, err := NewOutbound(t.Context(), nil, logger.NOP(), "out", out); o != nil || err == nil || !strings.Contains(err.Error(), "multiplex") {
			t.Fatalf("expected explicit rejection, not silent flow removal: %v", err)
		}
		out.Multiplex.Enabled = false
		client, err := NewOutbound(t.Context(), nil, logger.NOP(), "out", out)
		if err != nil {
			t.Fatal(err)
		}
		scope := adapter.NewScope(t.Context(), logger.NOP())
		if err = client.(*Outbound).Start(adapter.StartStateInitialize, scope); err != nil {
			t.Fatal(err)
		}
		scope.Close()
	}
}
