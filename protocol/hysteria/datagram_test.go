package hysteria

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/common/tls"
	qtls "github.com/sagernet/sing-quic"
)

type testQUICClient struct {
	tls.Config
	customQUICDialer
	seen *quic.Config
}

type customQUICDialer = qtls.Config

func (c *testQUICClient) Dial(_ context.Context, _ net.Conn, config *quic.Config) (*quic.Conn, error) {
	c.seen = config
	return nil, nil
}

func TestDatagramLimit(t *testing.T) {
	for _, tc := range []struct{ advertised, want int64 }{{0, 1200}, {16383, 1200}, {1100, 1100}} {
		original := &quic.Config{EnableDatagrams: true, MaxDatagramFrameSize: tc.advertised, InitialPacketSize: 1300, KeepAlivePeriod: time.Second}
		dialer := new(testQUICClient)
		client := &clientTLSConfig{Config: dialer}
		if _, err := client.Dial(t.Context(), nil, original); err != nil {
			t.Fatal(err)
		}
		got := dialer.seen
		if got == nil || got.MaxDatagramFrameSize != tc.want || !got.EnableDatagrams || got.InitialPacketSize != 1300 || got.KeepAlivePeriod != time.Second {
			t.Fatalf("unexpected QUIC options for limit %d: %+v", tc.want, got)
		}
		if got == original || original.MaxDatagramFrameSize != tc.advertised {
			t.Fatal("shared QUIC config mutated")
		}
	}
}
