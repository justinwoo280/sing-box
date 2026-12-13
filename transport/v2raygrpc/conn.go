package v2raygrpc

import (
	"context"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common/baderror"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"google.golang.org/grpc"
)

var _ net.Conn = (*GRPCConn)(nil)

type GRPCConn struct {
	GunService
	cache       []byte
	cancel      context.CancelCauseFunc
	closeOnce   sync.Once
	readAccess  sync.Mutex
	writeAccess sync.Mutex
	writeHunk   Hunk
}

func NewGRPCConn(service GunService, cancel context.CancelCauseFunc) net.Conn {
	conn := &GRPCConn{
		GunService: service,
		cancel:     cancel,
	}
	if client, isClient := service.(grpc.ClientStream); isClient {
		return &GRPCClientConn{GRPCConn: conn, client: client}
	}
	return conn
}

func (c *GRPCConn) Read(b []byte) (n int, err error) {
	c.readAccess.Lock()
	defer c.readAccess.Unlock()
	if len(c.cache) > 0 {
		n = copy(b, c.cache)
		c.cache = c.cache[n:]
		return
	}
	hunk, err := c.Recv()
	err = baderror.WrapGRPC(err)
	if err != nil {
		return
	}
	n = copy(b, hunk.Data)
	if n < len(hunk.Data) {
		c.cache = hunk.Data[n:]
	}
	return
}

func (c *GRPCConn) ReadBuffer(buffer *buf.Buffer) error {
	c.readAccess.Lock()
	defer c.readAccess.Unlock()
	if len(c.cache) > 0 {
		n, err := buffer.Write(c.cache)
		c.cache = c.cache[n:]
		return err
	}
	hunk, err := c.Recv()
	err = baderror.WrapGRPC(err)
	if err != nil {
		return err
	}
	n, err := buffer.Write(hunk.Data)
	if n < len(hunk.Data) {
		c.cache = hunk.Data[n:]
	}
	return err
}

func (c *GRPCConn) Write(b []byte) (n int, err error) {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	c.writeHunk.Data = b
	defer func() { c.writeHunk.Data = nil }()
	err = baderror.WrapGRPC(c.Send(&c.writeHunk))
	if err != nil {
		return
	}
	return len(b), nil
}

func (c *GRPCConn) WriteBuffer(buffer *buf.Buffer) error {
	defer buffer.Release()
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	c.writeHunk.Data = buffer.Bytes()
	defer func() { c.writeHunk.Data = nil }()
	return baderror.WrapGRPC(c.Send(&c.writeHunk))
}

func (c *GRPCConn) Close() error {
	c.closeOnce.Do(func() {
		if c.cancel != nil {
			c.cancel(nil)
		}
	})
	return nil
}

func (c *GRPCConn) LocalAddr() net.Addr {
	return M.Socksaddr{}
}

func (c *GRPCConn) RemoteAddr() net.Addr {
	return M.Socksaddr{}
}

func (c *GRPCConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GRPCConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GRPCConn) SetWriteDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *GRPCConn) NeedAdditionalReadDeadline() bool {
	return true
}

func (c *GRPCConn) Upstream() any {
	return c.GunService
}

var _ N.WriteCloser = (*GRPCClientConn)(nil)

type GRPCClientConn struct {
	*GRPCConn
	client grpc.ClientStream
}

func (c *GRPCClientConn) CloseWrite() error {
	c.writeAccess.Lock()
	defer c.writeAccess.Unlock()
	return c.client.CloseSend()
}
