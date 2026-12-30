### Structure

```json
{
  "type": "vless",
  "tag": "vless-out",
  
  "server": "127.0.0.1",
  "server_port": 1080,
  "uuid": "bf000d23-0752-40b4-affe-68f7707a9661",
  "flow": "xtls-rprx-vision",
  "network": "tcp",
  "tls": {
    "enabled": true,
    "server_name": "example.com"
  },
  "packet_encoding": "",

  ... // Dial Fields
}
```

### Fields

#### server

==Required==

The server address.

#### server_port

==Required==

The server port.

#### uuid

==Required==

VLESS user id.

#### flow

VLESS Sub-protocol.

Available values:

* `xtls-rprx-vision`

Vision requires TLS or REALITY over TCP with the default Go TLS engine. Omit `transport` for direct TCP, or use `httpupgrade` with TLS. Disable outbound `multiplex`, `kernel_tx` and `kernel_rx`. A conflicting configuration is rejected instead of silently dropping `flow`.

Vision cannot use `http`, `ws` (including early data), `grpc` (including gRPC Lite), `quic`, or `xhttp` (ordinary or Cronet Browser, including `stream-one`). Unknown transports are rejected. To use a framed transport, keep TLS enabled and omit `flow` on both peers.

#### network

Enabled network

One of `tcp` `udp`.

Both is enabled by default.

#### tls

TLS configuration, see [TLS](/configuration/shared/tls/#outbound).

#### packet_encoding

UDP packet encoding, xudp is used by default.

| Encoding   | Description           |
|------------|-----------------------|
| (none)     | Disabled              |
| packetaddr | Supported by v2ray 5+ |
| xudp       | Supported by xray     |

#### multiplex

See [Multiplex](/configuration/shared/multiplex#outbound) for details.

#### transport

V2Ray Transport configuration, see [V2Ray Transport](/configuration/shared/v2ray-transport/).

### Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
