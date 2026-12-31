package ewp

import (
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/pipe"

	sewp "github.com/justinwoo280/sing-ewp"
)

// A native EWP association occupies one ordered stream. Interrupting its
// decoder on a read deadline can lose a partial frame and closes the stream.
// Keep at most one read in flight, including across deadline changes.
type ewpPacketConn struct {
	net.PacketConn
	deadlineMu    sync.Mutex
	readDeadline  pipe.Deadline
	writeDeadline time.Time
	start         sync.Once
	request       chan struct{}
	packets       chan ewpPacket
	done          chan struct{}
	closeOnce     sync.Once
	closeErr      error
}

type ewpPacket struct {
	buffer *buf.Buffer
	addr   net.Addr
	err    error
}

func newEWPPacketConn(conn net.PacketConn) N.NetPacketConn {
	return &ewpPacketConn{
		PacketConn:   conn,
		readDeadline: pipe.MakeDeadline(),
		request:      make(chan struct{}),
		packets:      make(chan ewpPacket),
		done:         make(chan struct{}),
	}
}

// Size the packet copy buffers in both directions. The actual payload limit
// depends on the encoded address and is enforced by sing-ewp on write.
func (*ewpPacketConn) ReaderMTU() int { return sewp.MaxFrameSize }
func (*ewpPacketConn) WriterMTU() int { return sewp.MaxFrameSize }

func (c *ewpPacketConn) readLoop() {
	defer close(c.packets)
	reader, _ := c.PacketConn.(sewp.DatagramReader)
	for {
		select {
		case <-c.done:
			return
		case <-c.request:
		}
		// The caller can time out and reuse its buffer while a frame is
		// still arriving. Take ownership of the decoded datagram if possible.
		var packet ewpPacket
		if reader != nil {
			var payload []byte
			payload, packet.addr, packet.err = reader.ReadDatagram()
			packet.buffer = buf.As(payload)
		} else {
			packet.buffer = buf.NewSize(sewp.MaxFrameSize)
			var n int
			n, packet.addr, packet.err = c.PacketConn.ReadFrom(packet.buffer.FreeBytes())
			packet.buffer.Truncate(n)
		}
		select {
		case <-c.done:
			packet.buffer.Release()
			return
		case c.packets <- packet:
		}
		if packet.err != nil {
			return
		}
	}
}

func (c *ewpPacketConn) read() (*buf.Buffer, net.Addr, error) {
	deadline := c.readDeadline.Wait()
	select {
	case <-c.done:
		return nil, nil, net.ErrClosed
	case <-deadline:
		return nil, nil, os.ErrDeadlineExceeded
	default:
	}
	c.start.Do(func() { go c.readLoop() })
	for {
		select {
		case <-c.done:
			return nil, nil, net.ErrClosed
		case <-deadline:
			return nil, nil, os.ErrDeadlineExceeded
		case c.request <- struct{}{}:
			// No new request can be accepted until the result is consumed.
		case packet, ok := <-c.packets:
			if !ok {
				return nil, nil, net.ErrClosed
			}
			if packet.err != nil {
				packet.buffer.Release()
				return nil, nil, packet.err
			}
			return packet.buffer, packet.addr, nil
		}
	}
}

func (c *ewpPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	packet, addr, err := c.read()
	if err != nil {
		return 0, nil, err
	}
	defer packet.Release()
	if packet.Len() > len(p) {
		return 0, addr, N.ErrPacketTooBig
	}
	return copy(p, packet.Bytes()), addr, nil
}

func (c *ewpPacketConn) WriteTo(p []byte, address net.Addr) (n int, err error) {
	// Don't start a record if the deadline has already passed. Once a write
	// starts, only the carrier can interrupt it and the stream may be lost.
	c.deadlineMu.Lock()
	deadline := c.writeDeadline
	c.deadlineMu.Unlock()
	select {
	case <-c.done:
		return 0, net.ErrClosed
	default:
	}
	if !deadline.IsZero() && !time.Now().Before(deadline) {
		return 0, os.ErrDeadlineExceeded
	}
	// Preserve domain addresses and translate sing's Socksaddr to EWP.
	if writer, ok := c.PacketConn.(interface {
		WriteToAddress([]byte, sewp.Address) (int, error)
	}); ok {
		n, err = writer.WriteToAddress(p, socksaddrToEWP(M.SocksaddrFromNet(address).Unwrap()))
	} else {
		n, err = c.PacketConn.WriteTo(p, address)
	}
	if errors.Is(err, sewp.ErrFrameTooLarge) {
		// sing's packet copier can discard one oversized datagram and continue.
		err = fmt.Errorf("%w: %w", N.ErrPacketTooBig, err)
	}
	return n, err
}

func (c *ewpPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	n, address, err := c.ReadFrom(buffer.FreeBytes())
	if err != nil {
		return M.Socksaddr{}, err
	}
	buffer.Truncate(buffer.Len() + n)
	return M.SocksaddrFromNet(address).Unwrap(), nil
}

// Let the forwarding loop take ownership of the receive buffer instead of
// allocating a second full-size UDP buffer and copying into it.
func (c *ewpPacketConn) CreateReadWaiter() (N.PacketReadWaiter, bool) {
	return &ewpPacketReadWaiter{conn: c}, true
}

type ewpPacketReadWaiter struct {
	conn    *ewpPacketConn
	options N.ReadWaitOptions
}

func (w *ewpPacketReadWaiter) InitializeReadWaiter(options N.ReadWaitOptions) bool {
	w.options = options
	return false
}

func (w *ewpPacketReadWaiter) WaitReadPacket() (*buf.Buffer, M.Socksaddr, error) {
	packet, addr, err := w.conn.read()
	if err != nil {
		return nil, M.Socksaddr{}, err
	}
	return w.options.Copy(packet), M.SocksaddrFromNet(addr).Unwrap(), nil
}

func (c *ewpPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	defer buffer.Release()
	return common.Error(c.WriteTo(buffer.Bytes(), destination))
}

func (c *ewpPacketConn) SetReadDeadline(t time.Time) error {
	return c.setDeadlines(&t, nil)
}

func (c *ewpPacketConn) SetWriteDeadline(t time.Time) error {
	return c.setDeadlines(nil, &t)
}

func (c *ewpPacketConn) SetDeadline(t time.Time) error {
	return c.setDeadlines(&t, &t)
}

func (c *ewpPacketConn) setDeadlines(read, write *time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	select {
	case <-c.done:
		return net.ErrClosed
	default:
	}
	if read != nil {
		c.readDeadline.Set(*read)
	}
	if write != nil {
		if err := c.PacketConn.SetWriteDeadline(*write); err != nil {
			return err
		}
		c.writeDeadline = *write
	}
	return nil
}

func (c *ewpPacketConn) Close() error {
	c.closeOnce.Do(func() {
		close(c.done)
		c.deadlineMu.Lock()
		c.readDeadline.Set(time.Time{})
		c.deadlineMu.Unlock()
		c.closeErr = c.PacketConn.Close()
	})
	return c.closeErr
}
