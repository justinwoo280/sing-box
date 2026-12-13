package obfs

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"

	B "github.com/sagernet/sing/common/buf"
)

type recordingConn struct {
	net.Conn
	output bytes.Buffer
}

func (c *recordingConn) Write(p []byte) (int, error) {
	return c.output.Write(p)
}

func TestTLSObfsWriteBuffer(t *testing.T) {
	raw := new(recordingConn)
	conn := NewTLSObfs(raw, "example.com")
	if _, err := conn.Write([]byte{0}); err != nil {
		t.Fatal(err)
	}
	raw.output.Reset()

	payload := bytes.Repeat([]byte("x"), chunkSize+3)
	buffer := B.NewSize(5 + len(payload))
	buffer.Resize(5, 0)
	if _, err := buffer.Write(payload); err != nil {
		t.Fatal(err)
	}
	writer, ok := conn.(interface{ WriteBuffer(*B.Buffer) error })
	if !ok {
		t.Fatal("TLS obfs does not implement WriteBuffer")
	}
	if err := writer.WriteBuffer(buffer); err != nil {
		t.Fatal(err)
	}

	data := raw.output.Bytes()
	offset, payloadOffset := 0, 0
	for payloadOffset < len(payload) {
		if len(data)-offset < 5 {
			t.Fatalf("truncated TLS-obfs record header at %d", offset)
		}
		if !bytes.Equal(data[offset:offset+3], []byte{0x17, 0x03, 0x03}) {
			t.Fatalf("record header at %d: %x", offset, data[offset:offset+5])
		}
		length := int(binary.BigEndian.Uint16(data[offset+3 : offset+5]))
		if length > chunkSize || offset+5+length > len(data) {
			t.Fatalf("invalid record length %d at %d", length, offset)
		}
		if !bytes.Equal(data[offset+5:offset+5+length], payload[payloadOffset:payloadOffset+length]) {
			t.Fatalf("record payload mismatch at %d", offset)
		}
		offset += 5 + length
		payloadOffset += length
	}
	if offset != len(data) {
		t.Fatalf("unexpected trailing record data: %d bytes", len(data)-offset)
	}
}
