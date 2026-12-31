package main

import (
	"bytes"
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/gofrs/uuid/v5"
	sewp "github.com/justinwoo280/sing-ewp"
	"github.com/stretchr/testify/require"
)

func ewp14Options(t *testing.T) option.Options {
	t.Helper()
	user, err := uuid.DefaultGenerator.NewV4()
	require.NoError(t, err)
	privateKey, publicKey, err := sewp.GenerateSigningIdentity()
	require.NoError(t, err)
	_, certPem, keyPem := createSelfSignedCertificate(t, "example.org")

	return option.Options{
		Inbounds: []option.Inbound{
			{
				Type: C.TypeMixed,
				Tag:  "mixed-in",
				Options: &option.HTTPMixedInboundOptions{ListenOptions: option.ListenOptions{
					Listen: common.Ptr(badoption.Addr(netip.IPv4Unspecified())), ListenPort: clientPort,
				}},
			},
			{
				Type: C.TypeEWP,
				Tag:  "ewp-in",
				Options: &option.EWPInboundOptions{
					ListenOptions:     option.ListenOptions{Listen: common.Ptr(badoption.Addr(netip.IPv4Unspecified())), ListenPort: serverPort},
					Users:             []option.EWPUser{{Name: "test", UUID: user.String()}},
					ServerID:          "example.org",
					SigningPrivateKey: privateKey,
					InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{TLS: &option.InboundTLSOptions{
						Enabled: true, ServerName: "example.org", CertificatePath: certPem, KeyPath: keyPem,
					}},
				},
			},
		},
		Outbounds: []option.Outbound{
			{Type: C.TypeDirect, Tag: "direct-out"},
			{
				Type: C.TypeEWP,
				Tag:  "proxy-out",
				Options: &option.EWPOutboundOptions{
					ServerOptions:   option.ServerOptions{Server: "127.0.0.1", ServerPort: serverPort},
					UUID:            user.String(),
					ServerID:        "example.org",
					ServerPublicKey: publicKey,
					OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: &option.OutboundTLSOptions{
						Enabled: true, ServerName: "example.org", CertificatePath: certPem,
					}},
				},
			},
		},
		Route: &option.RouteOptions{Rules: []option.Rule{{Type: C.RuleTypeDefault, DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{Inbound: []string{"mixed-in"}},
			RuleAction:     option.RuleAction{Action: C.RuleActionTypeRoute, RouteOptions: option.RouteActionOptions{Outbound: "proxy-out"}},
		}}}},
	}
}

func TestEWP14TCP(t *testing.T) {
	startInstance(t, ewp14Options(t))
	testTCP(t, clientPort, testPort)
}

func TestEWP14UDP(t *testing.T) {
	const idle = 400 * time.Millisecond
	options := ewp14Options(t)
	for _, action := range []option.RuleAction{
		{Action: C.RuleActionTypeSniff, SniffOptions: option.RouteActionSniff{Sniffer: []string{"stun"}}},
		{Action: C.RuleActionTypeRoute, RouteOptions: option.RouteActionOptions{
			Outbound:                     "direct-out",
			RawRouteOptionsActionOptions: option.RawRouteOptionsActionOptions{UDPTimeout: badoption.Duration(idle)},
		}},
	} {
		options.Route.Rules = append(options.Route.Rules, option.Rule{Type: C.RuleTypeDefault, DefaultOptions: option.DefaultRule{
			RawDefaultRule: option.RawDefaultRule{Inbound: []string{"ewp-in"}},
			RuleAction:     action,
		}})
	}
	instance := startInstance(t, options)
	outbound, loaded := instance.Outbound().Outbound("proxy-out")
	require.True(t, loaded)
	peer, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer peer.Close()
	dst := M.SocksaddrFromNet(peer.LocalAddr())
	pc, err := outbound.ListenPacket(t.Context(), dst)
	require.NoError(t, err)
	defer pc.Close()
	buf := make([]byte, sewp.MaxFrameSize)
	require.NoError(t, pc.SetReadDeadline(time.Now().Add(30*time.Millisecond)))
	_, _, err = pc.ReadFrom(buf)
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	deadline := time.Now().Add(5 * time.Second)
	require.NoError(t, pc.SetDeadline(deadline))
	require.NoError(t, peer.SetDeadline(deadline))

	// Exercise the sniffer's cached first datagram and the normal copy path.
	var src net.Addr
	for _, size := range []int{32768, 48000} {
		payload := bytes.Repeat([]byte{0xa5}, size)
		n, err := pc.WriteTo(payload, dst)
		require.NoError(t, err)
		require.Equal(t, size, n)
		n, src, err = peer.ReadFrom(buf)
		require.NoError(t, err)
		require.Equal(t, size, n)
		require.True(t, bytes.Equal(payload, buf[:n]))
	}

	// No further uploads. Downloads must keep the route alive across multiple
	// read deadlines. Once both directions go idle, the server must close it.
	for i := range 18 {
		time.Sleep(idle / 8)
		payload := bytes.Repeat([]byte{byte(i)}, 32768)
		_, err = peer.WriteTo(payload, src)
		require.NoError(t, err)
		n, addr, err := pc.ReadFrom(buf)
		require.NoError(t, err)
		require.Equal(t, dst, M.SocksaddrFromNet(addr).Unwrap())
		require.Equal(t, len(payload), n)
		require.True(t, bytes.Equal(payload, buf[:n]))
	}
	_, _, err = pc.ReadFrom(buf)
	require.ErrorIs(t, err, io.EOF)
}
