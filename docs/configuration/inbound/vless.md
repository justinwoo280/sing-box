### Structure

```json
{
  "type": "vless",
  "tag": "vless-in",

  ... // Listen Fields

  "users": [
    {
      "name": "sekai",
      "uuid": "bf000d23-0752-40b4-affe-68f7707a9661",
      "flow": ""
    }
  ],
  "tls": {},
  "multiplex": {},
  "transport": {}
}
```

### Listen Fields

See [Listen Fields](/configuration/shared/listen/) for details.

### Fields

#### users

==Required==

VLESS users.

#### users.uuid

==Required==

VLESS user id.

#### users.flow

VLESS Sub-protocol.

Available values:

* `xtls-rprx-vision`

Vision requires TLS or REALITY over TCP. Omit `transport` for direct TCP, or use `httpupgrade` with TLS. HTTPUpgrade hands back the connection after the HTTP 101 response. Disable `kernel_tx` and `kernel_rx`.

The transport is shared by all users. If any user specifies Vision, `sing-box check` rejects `http`, `ws`, `grpc`, `quic`, `xhttp` and unrecognized transports. For these transports, omit `flow` on both peers. A user conflict is reported as `users[i].flow` (zero-based).

#### tls

TLS configuration, see [TLS](/configuration/shared/tls/#inbound).

#### multiplex

See [Multiplex](/configuration/shared/multiplex#inbound) for details.

#### transport

V2Ray Transport configuration, see [V2Ray Transport](/configuration/shared/v2ray-transport/).
