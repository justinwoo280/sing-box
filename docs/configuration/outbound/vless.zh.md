### 结构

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
  
  ... // 拨号字段
}
```

### 字段

#### server

==必填==

服务器地址。

#### server_port

==必填==

服务器端口。

#### uuid

==必填==

VLESS 用户 ID。

#### flow

VLESS 子协议。

可用值：

* `xtls-rprx-vision`

Vision 需要 TCP 上的 TLS 或 REALITY 连接，使用默认的 Go TLS 引擎。直连时省略 `transport`，也可以使用启用 TLS 的 `httpupgrade`。请关闭出站 `multiplex`、`kernel_tx` 和 `kernel_rx`。配置冲突会直接报错，不会静默清空 `flow`。

Vision 不支持 `http`、`ws`（含早期数据）、`grpc`（含 gRPC Lite）、`quic` 或 `xhttp`（普通和 Cronet Browser，含 `stream-one`）。未识别的传输也会被拒绝。若要使用这些分帧传输，请保留 TLS，并在客户端和服务端对应用户上同时省略 `flow`。

#### network

启用的网络协议。

`tcp` 或 `udp`。

默认所有。

#### tls

TLS 配置, 参阅 [TLS](/zh/configuration/shared/tls/#出站)。

#### packet_encoding

UDP 包编码，默认使用 xudp。

| 编码         | 描述            |
|------------|---------------|
| (空)        | 禁用            |
| packetaddr | 由 v2ray 5+ 支持 |
| xudp       | 由 xray 支持     |

#### multiplex

参阅 [多路复用](/zh/configuration/shared/multiplex#出站)。

#### transport

V2Ray 传输配置，参阅 [V2Ray 传输层](/zh/configuration/shared/v2ray-transport/)。

### 拨号字段

参阅 [拨号字段](/zh/configuration/shared/dial/)。
