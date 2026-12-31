package ewp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	sewp "github.com/justinwoo280/sing-ewp"
	"github.com/stretchr/testify/require"
)

func TestEWPUDPAdapter(t *testing.T) {
	for _, address := range []string{"203.0.113.1:443", "[2001:db8::1]:443", "destination.test:443"} {
		t.Run(address, func(t *testing.T) {
			privateKey, publicKey, err := sewp.GenerateSigningIdentity()
			if err != nil {
				t.Fatal(err)
			}
			const uuid = "11111111-2222-3333-4444-555555555555"
			router := &ewpTestRouter{done: make(chan struct{})}
			inbound := &Inbound{router: router, logger: logger.NOP(), users: []option.EWPUser{{Name: "alice", UUID: uuid}}}
			inbound.service, err = sewp.NewServiceV23(&inboundHandler{owner: inbound}, privateKey, "udp-test", 0)
			if err != nil {
				t.Fatal(err)
			}
			defer inbound.service.Close()
			if err := inbound.service.AddUser(uuid); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			clientConn, serverConn := net.Pipe()
			defer clientConn.Close()
			defer serverConn.Close()
			serverDone := make(chan struct{})
			go func() {
				defer close(serverDone)
				inbound.NewConnection(ctx, serverConn, adapter.InboundContext{}, nil)
			}()
			client, err := sewp.NewClientV23(uuid, "udp-test", publicKey, 0)
			if err != nil {
				t.Fatal(err)
			}
			destination := M.ParseSocksaddr(address)
			packets, err := client.DialPacketConn(ctx, clientConn, socksaddrToEWP(destination))
			if err != nil {
				t.Fatal(err)
			}
			conn := bufio.NewBindPacketConn(newEWPPacketConn(packets), destination)
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			go func() {
				select {
				case <-router.done:
				case <-ctx.Done():
					return
				}
				router.mu.Lock()
				packetConn := router.packetConn
				router.mu.Unlock()
				_, _ = bufio.CopyPacket(packetConn, packetConn)
				_ = packetConn.Close()
			}()
			for index := 0; index < 3; index++ {
				payload := bytes.Repeat([]byte{byte(index + 1)}, 64+index)
				if _, err := conn.Write(payload); err != nil {
					t.Fatalf("datagram %d: %v", index, err)
				}
				got := make([]byte, len(payload)+1)
				n, err := conn.Read(got)
				if err != nil || !bytes.Equal(payload, got[:n]) {
					t.Fatalf("datagram %d: echo %x, error %v", index, got, err)
				}
			}
			router.mu.Lock()
			metadata := router.md
			router.mu.Unlock()
			if metadata.User != "alice" || metadata.Destination != destination {
				t.Fatalf("incorrect UDP metadata: %+v", metadata)
			}
			_ = conn.Close()
			select {
			case <-serverDone:
			case <-ctx.Done():
				t.Fatal("UDP session did not terminate")
			}
		})
	}
}

func TestEWPNativeUDP(t *testing.T) {
	ctx := t.Context()
	server, publicKey, _ := startEWPXHTTPTestInbound(t, ctx, "null", "", false)
	client := newEWPXHTTPTestOutbound(t, ctx, server, publicKey, "null", "", false)
	dst := M.ParseSocksaddr("192.0.2.1:53")
	pc, err := client.ListenPacket(ctx, dst)
	require.NoError(t, err)
	defer pc.Close()
	require.Implements(t, (*sewp.DatagramReader)(nil), pc.(*ewpPacketConn).PacketConn)

	// A timed-out short read must not limit the next caller's datagram.
	require.NoError(t, pc.SetDeadline(time.Now().Add(30*time.Millisecond)))
	_, _, err = pc.ReadFrom(make([]byte, 1))
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	n, err := pc.WriteTo([]byte("expired"), dst)
	require.Zero(t, n)
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)
	require.NoError(t, pc.SetDeadline(time.Now().Add(5*time.Second)))

	// A single oversize packet must not terminate the association.
	n, err = pc.WriteTo(make([]byte, 65507), dst)
	require.Zero(t, n)
	require.ErrorIs(t, err, sewp.ErrFrameTooLarge)
	require.True(t, N.IsPacketTooBig(err))
	for _, tc := range []struct {
		peer string
		size int
	}{
		{"192.0.2.1:53", 32768},
		{"[2001:db8::1]:443", 0},
		{"destination.test:443", 16385},
		{"192.0.2.2:1234", 64},
	} {
		peer := M.ParseSocksaddr(tc.peer)
		payload := bytes.Repeat([]byte{byte(tc.size + 1)}, tc.size)
		n, err = pc.WriteTo(payload, peer)
		require.NoError(t, err)
		require.Equal(t, len(payload), n)
		got := make([]byte, tc.size+1)
		n, addr, err := pc.ReadFrom(got)
		require.NoError(t, err)
		require.Equal(t, peer, M.SocksaddrFromNet(addr).Unwrap())
		require.Equal(t, payload, got[:n])
	}
	require.NoError(t, pc.Close())
	require.NoError(t, pc.Close())
}

type ownedPacketSource struct {
	net.PacketConn
	payload []byte
}

func (s *ownedPacketSource) ReadDatagram() ([]byte, net.Addr, error) {
	if s.payload == nil {
		return nil, nil, io.EOF
	}
	p := s.payload
	s.payload = nil
	return p, sewp.FqdnAddr{Fqdn: "echo.test", Port: 53}, nil
}

func (*ownedPacketSource) ReadFrom([]byte) (int, net.Addr, error) {
	return 0, nil, errors.New("unexpected fallback ReadFrom")
}

func (*ownedPacketSource) Close() error { return nil }

func TestEWPOwnedPacketHandoff(t *testing.T) {
	payload := bytes.Repeat([]byte{0x31}, 32768)
	pc := newEWPPacketConn(&ownedPacketSource{payload: payload})
	defer pc.Close()
	waiter, ok := bufio.CreatePacketReadWaiter(pc)
	require.True(t, ok)
	waiter.InitializeReadWaiter(N.ReadWaitOptions{})
	packet, source, err := waiter.WaitReadPacket()
	require.NoError(t, err)
	defer packet.Release()
	require.Equal(t, M.ParseSocksaddr("echo.test:53"), source)
	require.Equal(t, len(payload), packet.Len())
	require.Same(t, &payload[0], &packet.Bytes()[0])
	_, _, err = waiter.WaitReadPacket()
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, pc.Close())
	require.Equal(t, byte(0x31), packet.Bytes()[0])
}

// Simulate a message transport with a non-interruptible frame read. Only
// closing the carrier, not a deadline on it, unblocks the read.
type stalledPacketConn struct {
	net.PacketConn
	packets chan string
	reads   int
}

func (c *stalledPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	c.reads++
	packet, ok := <-c.packets
	if !ok {
		return 0, nil, net.ErrClosed
	}
	return copy(p, packet), M.ParseSocksaddr("echo.test:53"), nil
}

func (*stalledPacketConn) SetReadDeadline(time.Time) error { return os.ErrInvalid }
func (*stalledPacketConn) SetDeadline(time.Time) error     { return os.ErrInvalid }

func (c *stalledPacketConn) Close() error {
	close(c.packets)
	return nil
}

func TestEWPPacketDeadlineAndBoundaries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base := &stalledPacketConn{packets: make(chan string, 2)}
		pc := newEWPPacketConn(base)
		defer pc.Close()
		first := []byte{42}
		result := make(chan error, 8)
		go func() {
			_, _, err := pc.ReadFrom(first)
			result <- err
		}()
		synctest.Wait()
		require.Equal(t, 1, base.reads)
		require.NoError(t, pc.SetReadDeadline(time.Now()))
		require.ErrorIs(t, <-result, os.ErrDeadlineExceeded)
		for range 3 {
			require.NoError(t, pc.SetReadDeadline(time.Now().Add(time.Second)))
			_, _, err := pc.ReadFrom(first)
			require.ErrorIs(t, err, os.ErrDeadlineExceeded)
		}
		base.packets <- "late datagram"
		base.packets <- "next"
		synctest.Wait()
		require.Equal(t, 1, base.reads)
		require.NoError(t, pc.SetReadDeadline(time.Time{}))
		short := buf.NewSize(3)
		defer short.Release()
		_, err := pc.ReadPacket(short)
		require.True(t, N.IsPacketTooBig(err))
		require.Zero(t, short.Len())
		require.Equal(t, []byte{42}, first)
		waiter, ok := bufio.CreatePacketReadWaiter(pc)
		require.True(t, ok)
		waiter.InitializeReadWaiter(N.ReadWaitOptions{FrontHeadroom: 32, RearHeadroom: 16})
		packet, addr, err := waiter.WaitReadPacket()
		require.NoError(t, err)
		defer packet.Release()
		require.Equal(t, "next", string(packet.Bytes()))
		require.Equal(t, M.ParseSocksaddr("echo.test:53"), addr)
		require.GreaterOrEqual(t, packet.Start(), 32)
		require.GreaterOrEqual(t, packet.FreeLen(), 16)

		for range cap(result) {
			go func() {
				_, _, err := pc.ReadFrom(make([]byte, 8))
				result <- err
			}()
		}
		synctest.Wait()
		require.Equal(t, 3, base.reads)
		require.NoError(t, pc.Close())
		for range cap(result) {
			require.ErrorIs(t, <-result, net.ErrClosed)
		}
		require.ErrorIs(t, pc.SetReadDeadline(time.Time{}), net.ErrClosed)
	})
}

type flushCarrier struct {
	net.Conn
	flushes int
	closes  atomic.Int32
	err     error
}

func (*flushCarrier) NeedAdditionalReadDeadline() bool { return true }
func (c *flushCarrier) Flush() error {
	c.flushes++
	return c.err
}

func (c *flushCarrier) Close() error {
	c.closes.Add(1)
	return c.err
}

func TestEWPCarrierOwnership(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	underlying := &flushCarrier{Conn: client, err: errors.New("transport failure")}
	carrier := newEWPCarrier(underlying)
	require.ErrorIs(t, carrier.Flush(), underlying.err)
	require.Equal(t, 1, underlying.flushes)
	framer := sewp.NewLengthFramer(carrier)
	var group sync.WaitGroup
	for _, closer := range []func() error{carrier.Close, framer.Close, carrier.Close} {
		group.Go(func() {
			if err := closer(); !errors.Is(err, underlying.err) {
				t.Errorf("close lost transport error: %v", err)
			}
		})
	}
	group.Wait()
	require.Equal(t, int32(1), underlying.closes.Load())
}
