# Cronet Browser XHTTP

Set `"browser": true` on an outbound XHTTP transport and build with `with_cronet`.
Supported modes are `packet-up` (default), `stream-up` and `stream-one`. Cronet owns TLS,
HTTP/2 and connection reuse. The outbound dialer supplies TCP connections and
DNS/routing; QUIC is disabled for this integration. `xmux` settings are ignored.
SekaiMod exposes this as `Browser Dialer` under XHTTP for VLESS and EWP profiles.
`stream-one` requires TLS and HTTP/2 and permits writes before response headers.
Explicit `mode: "auto"` selects `packet-up` for ordinary connections and
`stream-one` for REALITY. Omitting `mode` keeps the Browser default `packet-up`.

### VLESS flow

Both the Go and Browser clients hand VLESS an HTTP stream. Vision needs direct
access to the underlying TLS connection, so `flow: "xtls-rprx-vision"` is
incompatible with XHTTP, including `stream-one`. For VLESS over XHTTP, omit
`flow` on the outbound and the corresponding inbound user. Keep TLS enabled.
For Vision use a direct TCP endpoint with TLS or REALITY, or HTTPUpgrade
over TLS if both peers support it. `sing-box check`
reports conflicting settings before a transport or native engine is created.

## gRPC streaming intermediaries

To use an intermediary that parses gRPC messages, enable `grpc_framing` on both
the outbound and the sing-xhttp inbound, using `stream-up` or `stream-one`:

```json
{
  "type": "xhttp",
  "browser": true,
  "mode": "stream-one",
  "path": "/xhttp",
  "grpc_framing": true
}
```

The server transport uses the same mode, path and framing option with `browser`
omitted. Configure TLS on the outbound and HTTP/2 on each gRPC proxy hop. The
framing option is also available to the ordinary Go XHTTP client and server.
It defaults to false and must remain disabled when connecting to stock Xray.

`path` names one protobuf service, such as `/example.Tunnel`; requests target
`/<service>/Tun`, defaulting to `/xhttp/Tun`. Bodies use gRPC's five-byte header
and protobuf `bytes data = 1`. Messages may contain up to 4 MiB; larger
application writes are split across messages. Compression, `no_grpc_header` and
query strings in the service path are unsupported. Both streaming directions
check `grpc-status`, including trailers-only errors.

In `stream-up`, the upload POST carries `X-Xhttp-Session`, and its response
heartbeats use the same gRPC framing. The separate download GET needs an ordinary
HTTP streaming route. `stream-one` carries both directions in one RPC. Proxy
request timeouts, streaming support and buffering limits still depend on the
deployment.

## Desktop binaries

The official Linux and Windows archives on the [sing-box releases page](https://github.com/SagerNet/sing-box/releases)
are built with `with_cronet with_purego` for the supported Cronet architectures.
They already contain the matching native library in the same directory as the
`sing-box` executable:

| Platform | Library |
| --- | --- |
| Linux `amd64`, `386`, `arm`, `arm64`, `riscv64`, `loong64` | `libcronet.so` |
| Windows `amd64`, `arm64` | `libcronet.dll` |

The other Linux and Windows archives use the normal build without Browser
support because no compatible PureGo Cronet binding is published for those
architectures.

Keep the library from the same archive and architecture next to the executable.
Do not rename it or mix it with a library from another Cronet or sing-box
version. Browser XHTTP will report a library-loading error if the file is
missing or incompatible. Linux package installs place `libcronet.so` in
`/usr/bin` beside `/usr/bin/sing-box`.

When using a self-built binary, build with `with_cronet with_purego` and obtain
the matching `libcronet.so` or `libcronet.dll` from the corresponding
[`cronet-go` native library release](https://github.com/justinwoo280/cronet-go/releases).
The source keeps the `github.com/sagernet/cronet-go` import path for compatibility,
but `sing-box` replaces it with the modified
[`justinwoo280/cronet-go` fork](https://github.com/justinwoo280/cronet-go) at build time.
The file must be copied into the same directory as `sing-box` before enabling
`"browser": true`.

```json
{
  "type": "xhttp",
  "browser": true,
  "mode": "packet-up",
  "host": "example.com",
  "path": "/xhttp"
}
```

The outbound TLS settings supply `server_name`, optional certificate PEM, ECH,
or REALITY credentials. Cronet performs the handshake and peer authentication.
Browser mode forces certificate verification and removes uTLS, insecure
verification, ALPN overrides other than the native `h2,http/1.1` pair, TLS
fragmentation, spoofing and other unsupported TLS overrides from profile
generated configuration.
Separate download settings, uTLS handshakes, TLS fragmentation/spoofing, client certificates and custom
TLS version/cipher overrides are not supported. Unsupported settings return a
construction error. `no_sse_header` is a server response setting.

The default system certificate store (including the store automatically
registered on Android) uses Cronet's native system-root verification. An
application store with custom roots or a non-system trust policy still requires
explicit outbound `tls.certificate` or `tls.certificate_path` PEM; its policy is
never silently replaced by system roots.

ECH supports `tls.ech.config`, `config_path`, or HTTPS-record discovery through
sing-box's DNS router. The actual JSON field for a separate lookup name is
`tls.ech.query_server_name` (not `ech_query_name`):

```json
{
  "enabled": true,
  "server_name": "inner.example.com",
  "ech": {
    "enabled": true,
    "query_server_name": "ech.example.com"
  }
}
```

This is the outbound `tls` object, alongside the `transport` object above. If
`query_server_name` is absent, the lookup uses `server_name`. Configuration is
fetched on dial and cached according to its DNS TTL. Lookup failures, empty
results and removal of an expired record fail the dial. The TCP endpoint remains
the outbound server address, independently of the lookup name, TLS name and
HTTP Host. An in-process DNS socketpair passes the configuration to Chromium's
native ECH handshake; QUIC remains disabled.

Enabling ECH also enables Strict ECH in the client-owned Cronet engine. Chromium
can retry with an authenticated, usable configuration, but empty or unusable
retry lists fail instead of falling back to ordinary TLS. Native tests assert
`ECHAccepted` for successful static, DNS and key-rotation cases in all three modes,
including framed `stream-up` and `stream-one`,
and capture TLS bytes to check that failure paths do not expose the inner hostname.

## REALITY

Browser supports the existing sing-box XHTTP REALITY server in all three modes,
including both framed streaming modes.
For example, configure a VLESS outbound as follows, replacing its endpoint,
UUID, server name, public key and short ID with the server's settings:

```json
{
  "type": "vless",
  "server": "192.0.2.1",
  "server_port": 443,
  "uuid": "11111111-2222-3333-4444-555555555555",
  "tls": {
    "enabled": true,
    "server_name": "www.example.com",
    "reality": {
      "enabled": true,
      "public_key": "<server X25519 public key in base64url>",
      "short_id": "0102030405060708"
    }
  },
  "transport": {
    "type": "xhttp",
    "browser": true,
    "mode": "packet-up",
    "path": "/xhttp"
  }
}
```

`with_cronet` is sufficient for the client; `tls.utls` and `with_utls` are not
required. For compatibility with existing REALITY profiles, an enabled `utls`
object with an unset or `chrome` fingerprint is accepted, but Cronet still owns
the handshake. Other fingerprint overrides are rejected. The existing sing-box
REALITY **server** still uses `with_utls`.

The native client uses X25519, HKDF-SHA256 and AES-256-GCM to seal the Session ID,
with the same hardcoded `ClientVer=1.8.1` as sing-box. It verifies the certificate's
HMAC before permitting an Ed25519 CertificateVerify that was not advertised by
Chromium. The CertificateVerify signature and TLS Finished are fully verified.
The emitted ClientHello retains Chromium's signature list, hybrid key share,
ALPN/ALPS, extension permutation and ECH GREASE.

The tested sing-box REALITY implementation omits ALPN in its response. Once the
handshake is authenticated, Cronet uses HTTP/2 with prior knowledge if the client
offered h2 and the peer omitted ALPN. An explicit ALPN response takes precedence.
This compatibility behavior requires successful REALITY authentication.

If REALITY authentication fails and the server forwards the connection to its
camouflage website, Cronet verifies the ordinary website certificate and finishes
the TLS handshake. The original XHTTP request then receives
`ERR_REALITY_AUTHENTICATION_FAILED`, while an independent `GET /` visits the
verified SNI on the **same TLS connection**. It uses Cronet's HTTP/2 or HTTP/1.1
stack, the engine's User-Agent and a generated `padding` cookie containing 30–61
zeroes. XHTTP paths, Host overrides, headers, cookies and upload data are never
copied into that request. Without ALPN, the ordinary website uses HTTP/1.1.

The camouflage response is read and discarded before closing the connection,
with a 30-second timeout. Redirects are not followed. Cancelling the failed XHTTP
request does not interrupt this background visit; closing the engine does.
Camouflage connections have private pools and cannot be reused for XHTTP.
Untrusted, expired or wrong-host website certificates and invalid TLS handshake
signatures/Finished messages do not trigger a camouflage request.

REALITY uses an engine dedicated to the configured endpoint. TLS resumption and
0-RTT are disabled, while HTTP/2 connections remain reusable. ECH, custom CA roots,
kTLS and QUIC cannot be combined with Browser REALITY. Unsupported HelloRetryRequest
handshakes fail. REALITY timestamps currently use the native system clock.

## Building and testing

`go.mod` pins the published Cronet fork with Browser XHTTP, `stream-one`, gRPC
framing, Host authority mapping, Strict ECH and REALITY, plus the matching
sing-xhttp implementation. Its replacements cover the root, `all` and all 29
native ABI modules; the standalone `test` module carries the same pins.
Normal builds use these published modules with `GOWORK=off`:

```sh
GOWORK=off go build -tags 'with_cronet with_purego' ./cmd/sing-box
```

For local development against both sibling checkouts, `../sing-xhttp` and
`../cronet-go`, use the supplied workspace explicitly:

```sh
GOWORK="$PWD/go.work.browser.example" go build -tags 'with_cronet with_purego' ./cmd/sing-box
```

For PureGo, obtain the matching native library directory from the pinned module
and distribute `libcronet.so` alongside the binary or set `LD_LIBRARY_PATH`:

```sh
GOWORK=off go mod download github.com/sagernet/cronet-go/lib/linux_amd64
GOWORK=off go list -m -f '{{.Dir}}' github.com/sagernet/cronet-go/lib/linux_amd64
```

For CGO local development, build/package the sibling Cronet library and use its
Chromium compiler environment:

```sh
# Run in ../cronet-go:
go run ./cmd/build-naive --target=linux/amd64 download-toolchain
go run ./cmd/build-naive --target=linux/amd64 build
go run ./cmd/build-naive --target=linux/amd64 package --local
eval "$(go run ./cmd/build-naive --target=linux/amd64 env --export)"

# Then run in sing-box, preserving the exported environment:
GOWORK="$PWD/go.work.browser.example" go build -tags with_cronet ./cmd/sing-box
```

The native integration tests use `with_cronet_test` in addition to the build
tags. They run Browser clients against the real sing-xhttp server over HTTP/2.
Include `with_utls` to run the existing REALITY server inside the tests:

```sh
GOWORK=off \
LD_LIBRARY_PATH="$(GOWORK=off go list -m -f '{{.Dir}}' github.com/sagernet/cronet-go/lib/linux_amd64)" \
go test -count=1 -race -timeout 45s \
  -tags 'with_cronet with_purego with_cronet_test with_utls' \
  ./transport/v2rayxhttp ./common/tls ./protocol/vless ./protocol/ewp
```

REALITY tests cover all three modes and both framed streaming modes, X25519 and
X25519MLKEM768, 2 MB echo, authenticated HTTP/2 reuse and reconnect, wrong public
keys/short IDs, actual Session ID
decryption, and the full VLESS outbound/inbound path without a client uTLS setting.
Wrong-credential cases cover both an untrusted target (no HTTP request) and a
trusted target (independent camouflage GET following the server's TLS forwarding).
Both CGO and PureGo passed on Linux/amd64. Native cryptographic failure tests and
their commands are documented in cronet-go's `test/native/README.md`.

The transport tests also send uploads larger than 4 MiB through a grpc-go proxy
that decodes and re-encodes every message, including stream-up heartbeats. Cronet's
native tests check response trailers, recovery from a read deadline inside a
frame, download tails after upload EOF, and callback cleanup during concurrent
connection/client closure. These Go changes use the existing native bidirectional
API and do not add a native-library capability requirement.

EWP integration tests run actual authenticated inbound/outbound sessions in all
five mode/framing combinations over ordinary TLS and REALITY, checking TCP and
UDP traffic across successive sessions. The UDP adapter preserves IPv4, IPv6
and domain destinations through sing-box's packet interfaces.

Downstream modules, including `test` and SekaiMod's `libcore`, must carry the same
Cronet replacements: Go does not inherit replacements from dependencies.

For SekaiMod/Android, the existing `gomobile bind` path should statically link
the Android `libcronet.a` for every selected ABI into `libcore.aar`, with
`with_cronet` enabled and without `with_purego`. No additional `libcronet.so` is
needed. See the sibling [Android integration guide](../../../cronet-go/ANDROID_BROWSER.md).
The Android arm64 native archive, AAR and an API-23 SekaiMod debug APK have been
built and checked separately; see the guide for commands and artifact locations.
Android device/VPN behavior and the other Android ABIs remain unverified.
