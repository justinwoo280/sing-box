package vless

import (
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-vmess/vless"
	E "github.com/sagernet/sing/common/exceptions"
)

// Vision needs the TLS connection itself. HTTPUpgrade hands it back after
// the 101 response. New transports must opt in only after verifying both ends.
func checkVisionTransport(transport *option.V2RayTransportOptions, tlsEnabled, kernelTLS bool) error {
	if transport != nil && transport.Type != C.V2RayTransportTypeHTTPUpgrade {
		if transport.Type == "" {
			return E.New(vless.FlowVision, " requires a transport type or no transport block")
		}
		return E.New(vless.FlowVision, " is incompatible with ", transport.Type, " transport; omit transport or use httpupgrade")
	}
	if !tlsEnabled {
		return E.New(vless.FlowVision, " requires TLS or REALITY (tls.enabled: true)")
	}
	if kernelTLS {
		return E.New(vless.FlowVision, " is incompatible with kernel_tx and kernel_rx")
	}
	return nil
}
