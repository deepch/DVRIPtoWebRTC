**English** · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guide](doc/guide.md) · [API](doc/api.md) · [Configuration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**Media path** · DVRIP → WebRTC · H.264 · G.711 A-law

Watch a recorder channel in the browser or open the grid for several channels.

Watch DVRIP cameras in a browser over WebRTC. One small Go binary, no ffmpeg,
no GStreamer, no transcoding: H.264 from the recorder goes to the browser as is,
with sub-second latency.

> For RTSP cameras see [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC).
> For HLS, MSE, a REST API and more protocols see
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Instant start.** Always-on cameras keep their last GOP, so a new
  viewer gets a picture in a fraction of a second.
- **H.264** video and **G.711 A-law** audio, passed through without
  transcoding. The recorder session is DVRIP over TCP.
- **One port for the internet.** `webrtc_port` puts all media on one UDP
  and TCP port; TURN for the strictest networks.
- **Grid, embed, mobile.** All cameras on one page, a bare player for
  iframes, a layout that works on phones.
- **Small.** One static binary with the UI inside, no cgo, no ffmpeg.

| Guide | Architecture | API |
|---|---|---|
| [install, network recipes, UI, embedding, troubleshooting](doc/guide.md) | [diagrams of the data flow, lifecycle and timeouts](doc/architecture.md) | [signalling endpoints with examples](doc/api.md) |

## Quick start

Requires Go 1.26 or newer (the official toolchain, not gccgo).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# put your recorder URL into config.json
go run .
```

Open <http://127.0.0.1:8083>. The web UI is embedded into the binary, so a
built binary runs from any directory:

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

WebRTC media goes over UDP ports picked at runtime, so with Docker use
`--network host`, or put every viewer on one port with `webrtc_port`, publish
it (`-p 8443:8443/udp -p 8443:8443/tcp`) and put the host's IP into
`ice_candidates`.

## How it works

```mermaid
flowchart LR
    cam["recorder"] -- "DVRIP" --> hub["stream.Hub<br/>one session per camera"]
    hub --> gop[("GOP cache")]
    gop --> p1["WebRTC peer"] -- "SRTP" --> b1["browser"]
    gop --> p2["WebRTC peer"] -- "SRTP" --> b2["browser"]
```

1. The player page asks `GET /stream/codec/{name}` which tracks the stream
   has. This starts an on-demand stream and waits for its codecs (for H.264,
   until SPS and PPS are known).
2. The browser sends its SDP offer to `POST /stream/receiver/{name}`. The
   server answers; once the peer is connected it subscribes a viewer to the
   stream and starts copying packets into the WebRTC peer.
3. A viewer of an always-on stream starts at the newest key frame (the
   stream keeps its last GOP), so the picture shows at once; an on-demand
   stream starts at the next key frame. A viewer that falls behind
   loses packets and resumes at the next key frame, so it never shows a
   broken picture and never slows down other viewers.
4. When the browser goes away the peer is closed and the viewer released.
   An on-demand stream disconnects from the recorder when it has had no
   viewers for 20 s; an always-on stream reconnects forever.

[doc/architecture.md](doc/architecture.md) has the sequence, lifecycle and
network diagrams.

The code is four packages:

| Package | Job |
|---|---|
| `internal/config` | `config.json`: parse, defaults, validation |
| `internal/dvrip` | adapts vdk `format/dvrip` to a relay source |
| vdk `av/relay` | one session per camera, reconnects, fan-out to viewers (vdk `av/pubsub`) |
| `internal/server` | pages, signalling API, CORS, packets → vdk `webrtcv4` muxer |

`main.go` wires them together and handles flags and shutdown. vdk's relay
dialer speaks RTSP only, so the DVRIP client is attached through `relay.Options.Dial`.
The session shape is the hub's: subscribe, read the packet channel, write
`webrtcv4`.

## Configuration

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

| Key | Meaning |
|---|---|
| `http_port` | listen address, `:8083` or `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN URLs. They are used by the server **and** sent to the player, so a TURN server only has to be set here |
| `ice_username`, `ice_credential` | TURN credentials |
| `ice_candidates` | public IPs to announce (Docker bridge, cloud VM, 1:1 NAT) |
| `webrtc_port` | one port for every viewer, UDP and TCP (ICE-TCP, for networks that block UDP). The one port to forward on a router or publish from Docker. Not together with the range |
| `webrtc_port_min`, `webrtc_port_max` | UDP port range for media, both or none, min < max |
| `cross_origin_domains` | origins allowed by CORS. Empty: any origin, without credentials |
| `url` | `dvrip://` URL. Percent-encode special characters in the password (`@` → `%40`). See [guide](doc/guide.md#camera-urls) |
| `on_demand` | connect to the recorder only while somebody watches |
| `disable_audio` | do not set up the audio track |
| `max_viewers` | browsers watching at once, 0 for no limit; more get 429 |
| `udp` | accepted, and ignored. The vdk DVRIP client always uses TCP |
| `insecure_tls` | accepted, and ignored. DVRIP has no TLS |
| `debug` | passed to the client. This version of the client does not print a protocol trace |

Unknown keys are reported at start-up. Without a config file the server
starts with flags: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. `-config path` selects the file.

## HTTP API

| Request | Answer |
|---|---|
| `GET /` | redirect to the first stream's player |
| `GET /stream/player/{name}` | player page; `?embed=1` is the bare player for an `<iframe>` |
| `GET /grid` | every camera on one page; `?streams=a,b` picks some |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, one entry per playable track |
| `POST /stream/receiver/{name}` form `data` = base64 SDP offer | base64 SDP answer |
| `POST /stream` form `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` for any DVRIP URL |

Details, error codes and a browser example: [doc/api.md](doc/api.md).

Errors come back with a status code and a message: 404 unknown stream,
400 bad offer, 415 no playable track, 502 recorder not reachable (with the
recorder error). To embed a stream in your own page, add one transceiver per
track from `/stream/codec`, send the offer to `/stream/receiver` and set the
answer, as [`web/static/js/app.js`](web/static/js/app.js) does.

`POST /stream` connects to whatever URL the client sends. Do not expose it to
untrusted networks.

## Limitations

- **Codecs.** The vdk DVRIP client emits H.264 video and G.711 A-law
  (PCMA). Anything else it does not produce. The WebRTC muxer can also
  carry H.265, PCMU and Opus when a source offers them; this client does
  not. AAC, MP3 and MJPEG need transcoding and are out of scope. A stream
  with no playable track answers 415. Switch the recorder to H.264.
- **H.264 profile.** Browsers decode 4:2:0 only. B-frames and unusual
  profiles can stutter or stay black; use the recorder's baseline or main
  profile without B-frames when the picture is wrong.
- **Transport.** One TCP session to the recorder, port 34567 unless the
  URL sets another. `udp` and `insecure_tls` are kept so a config file
  has the same keys, and they do not change the session.
- **Network.** WebRTC needs a UDP path between the browser and the server.
  Over the internet, behind NAT or in Docker you need STUN, often TURN, or
  `webrtc_port` forwarded on the router plus the public IP in
  `ice_candidates`.

[doc/issues.md](doc/issues.md) lists what this version changes relative to
the old program, and what is missing in [vdk](https://github.com/deepch/vdk).

## Development

```bash
go test -race -short ./...   # unit tests
go test -race ./...          # plus the WebRTC end-to-end tests
```

The end-to-end tests run a real pion WebRTC client against the server,
also over the single `webrtc_port`, UDP and TCP. They do not open a
recorder.

## License

MIT. Authors: [deepch](https://github.com/deepch) (streaming),
[vdalex25](https://github.com/vdalex25) (web).

## Local setup · Go 1.26.0+

Use a test source you control. Keep credentials outside the checkout. Run one server at a time. Replace the example address with your own source before sharing this service.

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

The sample expects a local DVRIP test device on port 34567. The current client accepts `debug` for compatibility. See the [guide](doc/guide.md) for details.

### Local sample · [config.json](config.json)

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

Open the page below. Check the first keyframe, codec support and firewall rules if the player stays blank.

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

Use H.264 with a short keyframe interval. For WebRTC, check ICE connectivity even when HTTP works.

### Docker Compose · Linux

Build the image locally. The Compose example uses host networking on Linux. Use a private network.

```sh
docker compose -f doc/compose.yaml up --build
```

In a container, loopback points to the container. For a source on the host, use a reachable address in a private copy of the configuration.

For bridge networking, set the following fields under server and advertise a reachable host address in ice_candidates. `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### Verify the checkout

```sh
go test -short ./...
python3 .github/check_docs.py
```

Related projects · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
