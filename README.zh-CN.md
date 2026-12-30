[English](README.md) · [Русский](README.ru.md) · **简体中文** · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[指南](doc/guide.md) · [API](doc/api.md) · [配置](config.json) · [Compose](doc/compose.yaml) · [下载 v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**媒体路径** · DVRIP → WebRTC · H.264 · G.711 A-law

在浏览器中查看录像机通道，或用网格同时查看多个通道。

在浏览器里用 WebRTC 看 DVRIP 摄像机。一个小的 Go 程序，不用 ffmpeg，
不用 GStreamer，也不转码：录像机的 H.264 原样送到浏览器，延迟不到一秒。

> RTSP 摄像机见 [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC)。
> HLS、MSE、REST API 和其他协议见
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb)。

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **马上出画。** 一直连着的摄像机留着最近一个 GOP，新观众零点几秒就能看到画面。
- **H.264** 和 **G.711 A-law**，不转码。和录像机的会话是 TCP 上的 DVRIP。
- **上网只开一个端口。** `webrtc_port` 把媒体放在同一个 UDP 和 TCP 端口上；最严的网络用 TURN。
- **网格、嵌入、手机。** 所有摄像机在一页上，给 iframe 用的裸播放器，手机上能用的布局。
- **小。** 一个把界面嵌在里面的静态程序，没有 cgo，没有 ffmpeg。

| 指南 | 结构 | API |
|---|---|---|
| [安装、网络、界面、嵌入、排错](doc/guide.md) | [数据流、生命周期和超时](doc/architecture.md) | [信令接口和例子](doc/api.md) |

## 快速开始

需要 Go 1.26 或更新（官方工具链，不是 gccgo）。

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# 把录像机地址写进 config.json
go run .
```

打开 <http://127.0.0.1:8083>。网页界面嵌在程序里，编出来的程序在任何目录都能跑：

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker：

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

WebRTC 媒体走运行时选出的 UDP 端口。Docker 用 `--network host`，或者用
`webrtc_port` 把所有观众放在一个端口上，发布这个端口
（`-p 8443:8443/udp -p 8443:8443/tcp`），把主机 IP 写进 `ice_candidates`。

## 怎么工作

```mermaid
flowchart LR
    cam["录像机"] -- "DVRIP" --> hub["stream.Hub<br/>每路摄像机一个会话"]
    hub --> gop[("GOP 缓存")]
    gop --> p1["WebRTC 对端"] -- "SRTP" --> b1["浏览器"]
    gop --> p2["WebRTC 对端"] -- "SRTP" --> b2["浏览器"]
```

1. 播放页用 `GET /stream/codec/{name}` 问这条流有哪些轨道。按需的流会在这时连上，并等到编解码器就绪（H.264 要等到 SPS 和 PPS）。
2. 浏览器把 SDP offer 发到 `POST /stream/receiver/{name}`。服务器回答；对端连上之后订阅一个观众，把包抄进 WebRTC。
3. 一直连着的流从最新关键帧开始（流留着最近一个 GOP），所以画面马上出来。按需的流从下一个关键帧开始。落后的观众丢掉包，从下一个关键帧继续，不会放出破图，也不会拖慢别人。
4. 浏览器离开后，对端关掉，观众释放。按需的流如果 20 秒没人看，就和录像机断开。一直连着的流断了会再连。

时序、生命周期和网络图在 [doc/architecture.md](doc/architecture.md)。

代码是四个包：

| 包 | 做什么 |
|---|---|
| `internal/config` | `config.json`：解析、默认值、校验 |
| `internal/dvrip` | 把 vdk `format/dvrip` 适配成 relay 的源 |
| vdk `av/relay` | 每路摄像机一个会话、重连、分发给观众（vdk `av/pubsub`） |
| `internal/server` | 页面、信令 API、CORS、包 → vdk `webrtcv4` |

`main.go` 把它们接起来，并处理启动参数和退出。relay 自带的拨号只讲 RTSP，所以 DVRIP 客户端通过 `relay.Options.Dial` 接上。会话的形状和 hub 一样：订阅、包通道、写入 `webrtcv4`。

## 配置

```json
{
  "server": {
    "http_port": ":8083",
    "ice_servers": ["stun:stun.l.google.com:19302"],
    "ice_username": "",
    "ice_credential": "",
    "ice_candidates": [],
    "webrtc_port": 0,
    "webrtc_port_min": 0,
    "webrtc_port_max": 0,
    "cross_origin_domains": []
  },
  "streams": {
    "garage": {
      "url": "dvrip://127.0.0.1/Main",
      "on_demand": true,
      "disable_audio": false,
      "max_viewers": 0,
      "debug": false
    }
  }
}
```

| 键 | 含义 |
|---|---|
| `http_port` | 监听地址，`:8083` 或 `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN 地址。服务器**和**播放器都用，所以 TURN 只写在这里 |
| `ice_username`、`ice_credential` | TURN 的账号和密码 |
| `ice_candidates` | 要宣告的公网 IP（Docker 网桥、云主机、一对一 NAT） |
| `webrtc_port` | 所有观众共用一个端口，UDP 和 TCP（UDP 被拦时用 ICE-TCP）。路由器或 Docker 只转发这一个端口。不能和端口范围一起用 |
| `webrtc_port_min`、`webrtc_port_max` | 媒体的 UDP 端口范围，两个都写或都不写，min < max |
| `cross_origin_domains` | CORS 允许的来源。空：任意来源，不带凭据 |
| `url` | `dvrip://` 地址。密码里的特殊字符要百分号编码（`@` → `%40`）。见[指南](doc/guide.md#camera-urls) |
| `on_demand` | 只在有人看的时候连接录像机 |
| `disable_audio` | 不建立音轨 |
| `max_viewers` | 同时观看的浏览器数，0 表示不限制；多出来的得到 429 |
| `udp` | 会读入，然后忽略。vdk 的 DVRIP 客户端始终用 TCP |
| `insecure_tls` | 会读入，然后忽略。DVRIP 没有 TLS |
| `debug` | 传给客户端。这一版客户端不会打印协议跟踪 |

不认识的键会在启动时提示。没有配置文件时用参数启动：`-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`。`-config path` 选择文件。

## HTTP API

| 请求 | 响应 |
|---|---|
| `GET /` | 重定向到第一路的播放器 |
| `GET /stream/player/{name}` | 播放页；`?embed=1` 是给 `<iframe>` 的裸播放器 |
| `GET /grid` | 所有摄像机在一页；`?streams=a,b` 只选其中几路 |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`，每个能播的轨道一项 |
| `POST /stream/receiver/{name}` 表单 `data` = base64 的 SDP offer | base64 的 SDP answer |
| `POST /stream` 表单 `url`、`sdp64` | 任意 DVRIP 地址的 `{"tracks":["video"],"sdp64":"..."}` |

错误码和浏览器例子见 [doc/api.md](doc/api.md)。

错误带状态码和一行说明：404 没有这条流，400 offer 不对，415 没有能播的轨道，502 连不上录像机（附带录像机的错误）。要嵌进自己的页面，按 `/stream/codec` 的轨道各加一个 transceiver，把 offer 发到 `/stream/receiver`，再设置 answer，和 [`web/static/js/app.js`](web/static/js/app.js) 一样。

`POST /stream` 会连到客户端发来的任意地址。不要把它暴露到不受信任的网络。

## 限制

- **编码。** vdk 的 DVRIP 客户端只产出 H.264 和 G.711 A-law（PCMA）。WebRTC 复用器在来源提供时也能带 H.265、PCMU 和 Opus，这个客户端不提供。AAC、MP3、MJPEG 需要转码，不在范围内。没有能播的轨道时返回 415。把录像机改成 H.264。
- **H.264 档次。** 浏览器只解 4:2:0。B 帧和少见的档次会卡顿或黑屏；画面不对时，在录像机上用没有 B 帧的 baseline 或 main。
- **传输。** 到录像机只有一条 TCP。URL 不写端口时是 34567。`udp` 和 `insecure_tls` 留下来是为了配置文件有同样的键，它们不改变会话。
- **网络。** WebRTC 需要浏览器和服务器之间的 UDP 路径。上网、NAT 后面或 Docker 里，要用 STUN，常常还要 TURN，或者转发 `webrtc_port` 并把公网 IP 写进 `ice_candidates`。

[doc/issues.md](doc/issues.md) 写了这一版相对旧程序改了什么，以及 [vdk](https://github.com/deepch/vdk) 里还缺什么。

## 开发

```bash
go test -race -short ./...   # 单元测试
go test -race ./...          # 再加上 WebRTC 端到端测试
```

端到端测试用真实的 pion 客户端打服务器，也包括单个 `webrtc_port` 的 UDP 和 TCP。它们不会打开录像机。

## 许可

MIT。作者：[deepch](https://github.com/deepch)（流媒体），
[vdalex25](https://github.com/vdalex25)（网页）。

## 本地运行 · Go 1.26.0+

请使用自己的测试源。将凭据保存在仓库之外，每次只启动一个服务器。 共享服务前请改用自己的媒体源地址。

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### 配置 · [config.json](config.json)

```json
{
  "server": {
    "http_port": ":8083",
    "ice_servers": [
      "stun:stun.l.google.com:19302"
    ]
  },
  "streams": {
    "camera": {
      "on_demand": false,
      "disable_audio": true,
      "url": "dvrip://127.0.0.1:34567/Main"
    }
  }
}
```

打开下方页面。若没有画面，请检查首个关键帧、编解码器支持和防火墙规则。

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

使用关键帧间隔较短的 H.264。使用 WebRTC 时，即使 HTTP 正常也要检查 ICE 连接。

### Docker Compose · Linux

在本地构建镜像。Compose 示例使用 Linux 主机网络，请在私有网络中运行。

```sh
docker compose -f doc/compose.yaml up --build
```

容器中的回环地址指向容器自身。若媒体源在宿主机，请在私有配置副本中使用可达的地址。

使用桥接网络时，在 server 下设置以下字段，并在 ice_candidates 中填写可达的宿主机地址。 `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### 开发

```sh
go test -short ./...
python3 .github/check_docs.py
```

相关项目 · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
