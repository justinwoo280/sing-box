//go:build linux && go1.25 && badlinkname

package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/badtls"
	"github.com/sagernet/sing-box/common/ktls"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func TestKTLSTransmitOnlyReadAhead(t *testing.T) {
	caPath, certPath, keyPath := createSelfSignedCertificate(t, "example.org")
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	require.NoError(t, err)
	ca, err := os.ReadFile(caPath)
	require.NoError(t, err)
	roots := x509.NewCertPool()
	require.True(t, roots.AppendCertsFromPEM(ca))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	clientConn, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
	require.NoError(t, err)
	defer clientConn.Close()
	serverConn, err := listener.Accept()
	require.NoError(t, err)
	defer serverConn.Close()
	deadline := time.Now().Add(10 * time.Second)
	require.NoError(t, clientConn.SetDeadline(deadline))
	require.NoError(t, serverConn.SetDeadline(deadline))
	client := tls.Client(clientConn, &tls.Config{ServerName: "example.org", RootCAs: roots, MinVersion: tls.VersionTLS13})
	server := tls.Server(serverConn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	clientHandshake := make(chan error, 1)
	go func() { clientHandshake <- client.HandshakeContext(t.Context()) }()
	require.NoError(t, server.HandshakeContext(t.Context()))
	require.NoError(t, <-clientHandshake)

	// Reproduce a handshake read that also received multiple application
	// records, without depending on the kernel coalescing TCP segments.
	raw, err := badtls.NewRawConn(server)
	require.NoError(t, err)
	for _, part := range []string{"first", "second", "third"} {
		_, err = io.WriteString(client, part)
		require.NoError(t, err)
		var header [5]byte
		_, err = io.ReadFull(serverConn, header[:])
		require.NoError(t, err)
		raw.RawInput.Write(header[:])
		_, err = io.CopyN(raw.RawInput, serverConn, int64(binary.BigEndian.Uint16(header[3:])))
		require.NoError(t, err)
	}
	wrapped, err := ktls.NewConn(t.Context(), logger.NOP(), server, true, false)
	require.NoError(t, err)
	const want = "firstsecondthird"
	buf := make([]byte, len(want))
	_, err = io.ReadFull(wrapped, buf)
	require.NoError(t, err)
	require.Equal(t, want, string(buf))
	_, err = wrapped.Write(buf)
	require.NoError(t, err)
	_, err = io.ReadFull(client, buf)
	require.NoError(t, err)
	require.Equal(t, want, string(buf))
}
