package v2raygrpc

import (
	"context"
	"io"
	"testing"

	"github.com/sagernet/sing/common/buf"
	N "github.com/sagernet/sing/common/network"
)

type bufferGunService struct {
	sent    []byte
	receive *Hunk
}

func (s *bufferGunService) Context() context.Context { return context.Background() }

func (s *bufferGunService) Send(hunk *Hunk) error {
	s.sent = append(s.sent[:0], hunk.Data...)
	return nil
}

func (s *bufferGunService) Recv() (*Hunk, error) {
	if s.receive == nil {
		return nil, io.EOF
	}
	hunk := s.receive
	s.receive = nil
	return hunk, nil
}

func TestGRPCConnBufferIO(t *testing.T) {
	payload := []byte("buffer payload")
	service := &bufferGunService{receive: &Hunk{Data: append([]byte(nil), payload...)}}
	conn := NewGRPCConn(service, nil)

	writeBuffer := buf.NewSize(len(payload))
	if _, err := writeBuffer.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := conn.(N.ExtendedWriter).WriteBuffer(writeBuffer); err != nil {
		t.Fatal(err)
	}
	if string(service.sent) != string(payload) {
		t.Fatalf("sent payload: %q", service.sent)
	}

	readBuffer := buf.New()
	if err := conn.(N.ExtendedReader).ReadBuffer(readBuffer); err != nil {
		t.Fatal(err)
	}
	defer readBuffer.Release()
	if string(readBuffer.Bytes()) != string(payload) {
		t.Fatalf("received payload: %q", readBuffer.Bytes())
	}
}
