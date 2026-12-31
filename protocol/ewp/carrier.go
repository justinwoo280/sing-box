package ewp

import (
	"net"
	"sync"

	"github.com/sagernet/sing/common/bufio/deadline"
)

// The EWP framer and its application connection both close the same carrier.
// Share one close operation, including on handshake failure or cancellation.
type ewpCarrier struct {
	net.Conn
	close func() error
	flush func() error
}

func newEWPCarrier(conn net.Conn) *ewpCarrier {
	c := &ewpCarrier{Conn: conn}
	// The deadline wrapper may hide a message transport's flush operation.
	switch f := conn.(type) {
	case interface{ Flush() error }:
		c.flush = f.Flush
	case interface{ Flush() }:
		c.flush = func() error { f.Flush(); return nil }
	}
	if deadline.NeedAdditionalReadDeadline(conn) {
		c.Conn = deadline.NewConn(conn)
	}
	c.close = sync.OnceValue(c.Conn.Close)
	return c
}

func (c *ewpCarrier) Flush() error {
	if c.flush != nil {
		return c.flush()
	}
	return nil
}

func (c *ewpCarrier) Close() error  { return c.close() }
func (c *ewpCarrier) Upstream() any { return c.Conn }
