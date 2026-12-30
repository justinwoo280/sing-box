### 结构

```json
{
  "type": "vless",
  "tag": "vless-in",

  ... // 监听字段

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

### 监听字段

参阅 [监听字段](/zh/configuration/shared/listen/)。

### 字段

#### users

==必填==

VLESS 用户。

#### users.uuid

==必填==

VLESS 用户 ID。

#### users.flow

VLESS 子协议。

可用值：

* `xtls-rprx-vision`

Vision 需要 TCP 上的 TLS 或 REALITY 连接。直连时省略 `transport`；也可以使用启用 TLS 的 `httpupgrade`，它在收到 HTTP 101 响应后交还连接。请关闭 `kernel_tx` 和 `kernel_rx`。

所有用户共用同一入站传输。只要有人启用 Vision，`sing-box check` 就会拒绝 `http`、`ws`、`grpc`、`quic`、`xhttp` 和未识别的传输。使用这些传输时，请在客户端和对应入站用户上同时省略 `flow`。用户配置冲突会标明 `users[i].flow`，下标从 0 开始。

#### tls

TLS 配置, 参阅 [TLS](/zh/configuration/shared/tls/#入站)。

#### multiplex

参阅 [多路复用](/zh/configuration/shared/multiplex#入站)。

#### transport

V2Ray 传输配置，参阅 [V2Ray 传输层](/zh/configuration/shared/v2ray-transport/)。
