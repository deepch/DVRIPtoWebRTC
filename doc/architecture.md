# Architecture

How DVRIPtoWebRTC turns one DVRIP session per recorder into any number of
WebRTC peers, and why it is built this way. For setup see the
[guide](guide.md), for the HTTP endpoints the [API reference](api.md).

- [The big picture](#the-big-picture)
- [Packages](#packages)
- [Starting playback](#starting-playback)
- [Stream lifecycle](#stream-lifecycle)
- [Fan-out and the GOP cache](#fan-out-and-the-gop-cache)
- [A viewer's life](#a-viewers-life)
- [Network paths](#network-paths)
- [Timeouts](#timeouts)
- [Design rules](#design-rules)

## The big picture

```mermaid
flowchart LR
    subgraph cams["Recorders"]
        direction TB
        c1["DVRIP recorder<br/>H.264 / G.711 A-law"]
        c2["second channel<br/>or sub stream"]
    end

    subgraph srv["dvriptowebrtc: one Go binary"]
        direction LR
        hub["stream.Hub<br/>one DVRIP session<br/>per stream"]
        q[("GOP cache<br/>vdk av/pubsub")]
        mux1["viewer +<br/>webrtcv4 muxer"]
        mux2["viewer +<br/>webrtcv4 muxer"]
        mux3["viewer +<br/>webrtcv4 muxer"]
        hub --> q
        q --> mux1
        q --> mux2
        q --> mux3
    end

    subgraph browsers["Browsers"]
        direction TB
        b1["desktop"]
        b2["phone"]
        b3["iframe in<br/>your page"]
    end

    c1 -- "DVRIP TCP" --> hub
    c2 -- "DVRIP TCP" --> hub
    mux1 -- "SRTP" --> b1
    mux2 -- "SRTP" --> b2
    mux3 -- "SRTP" --> b3
```

Signalling (the SDP offer and answer) goes over the HTTP port, see
[Starting playback](#starting-playback). The server never decodes or
re-encodes video. Each frame from the recorder is a whole access unit,
kept in a small per-stream buffer and packetized again for every browser.
CPU use is dominated by SRTP encryption, which is per viewer.

## Packages

```mermaid
flowchart TD
    main["main.go<br/>flags, signals, wiring"]
    config["internal/config<br/>config.json: parse, defaults, validation"]
    dvrip["internal/dvrip<br/>format/dvrip adapted to relay.Source"]
    server["internal/server<br/>pages, signalling API, CORS, Forward"]
    web["web/<br/>templates, app.js, Tailwind CSS<br/>(embedded with go:embed)"]

    subgraph vdk["github.com/deepch/vdk"]
        stream["av/relay<br/>Hub, Stream, Viewer"]
        client["format/dvrip<br/>DVRIP client"]
        pubsub["av/pubsub<br/>GOP-aware packet queue"]
        webrtc["format/webrtcv4<br/>pion/webrtc v4 muxer"]
        codec["codec/h264parser"]
    end

    main --> config
    main --> dvrip
    main --> stream
    main --> server
    server --> stream
    server --> web
    server --> webrtc
    dvrip --> client
    stream --> dvrip
    stream --> pubsub
    client --> codec
    webrtc --> codec
```

| Package | Owns | Does not know about |
|---|---|---|
| `internal/config` | the JSON file, defaults, validation, unknown-key warnings | sessions, HTTP |
| `internal/dvrip` | the DVRIP dial, signal translation, presentation times | WebRTC, HTTP |
| vdk `av/relay` | reconnects, on-demand start and stop, the GOP cache, viewers | DVRIP, WebRTC, HTTP |
| `internal/server` | routes, templates, CORS, one muxer per peer, the viewer limit | DVRIP |
| `main.go` | flags, the single-port ICE listener, graceful shutdown | — |

`av/relay` hands out `av.Packet`s and `av.CodecData`. Its built-in dialer
is RTSP, so `main` passes `dvrip.Dial` as `relay.Options.Dial`. From the
hub down, a DVRIP session is the same shape as any other source: codecs,
a packet channel, stop and codec-update signals.

`format/dvrip` leaves `av.Packet.Time` at zero and sets `Duration`.
`webrtcv4` builds RTP timestamps from `Time`, and equal video times share
one timestamp, so the adapter advances `Time` from `Duration` when the
client did not. A source that already advances `Time` is left as it is.

The client's signal numbers are not the hub's (`SignalCodecUpdate` on the
client equals `SignalStop` on the hub). The adapter translates them.
Passing the channel through would drop the session on the first SPS.

## Starting playback

What happens between opening `/stream/player/garage` and the first
picture:

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser (app.js)
    participant S as HTTP server
    participant H as stream.Hub
    participant C as Recorder
    participant M as webrtcv4 muxer

    B->>S: GET /stream/codec/garage
    S->>H: Codecs(garage)
    alt on-demand stream, not running
        H->>C: TCP connect, login, monitor
        C-->>H: H.264 access units, SPS/PPS
    end
    H-->>S: H.264 (SPS+PPS known), PCMA
    S-->>B: [{"Type":"video"},{"Type":"audio"}]

    B->>B: one recvonly transceiver per track,<br/>createOffer, gather ICE
    B->>S: POST /stream/receiver/garage (data = base64 offer)
    S->>M: NewMuxer, WriteHeader(codecs, offer)
    M-->>S: answer (host candidates within 1 s)
    S-->>B: base64 answer
    B->>M: ICE checks, DTLS handshake
    M-->>S: Connected
    S->>H: Subscribe viewer
    H-->>M: cached GOP from the last key frame, then live packets
    M-->>B: SRTP: key frame first
    B->>B: first frame on screen
```

Two choices keep the first frame fast:

1. **The answer does not wait for slow ICE gathering.** The muxer returns
   after the host candidates (and any STUN results that came within 1 s).
2. **The viewer is subscribed only after the peer is connected**, and an
   always-on stream starts it at the newest cached key frame. The browser
   gets a decodable picture in its first packets instead of waiting up to a
   whole GOP.

Codecs are not known when `Dial` returns. The client sends them on its
codec-update signal after the first SPS and PPS. The hub waits for that
before it answers `/stream/codec`.

## Stream lifecycle

Each configured stream has one worker goroutine. `on_demand` decides when
it runs.

```mermaid
stateDiagram-v2
    [*] --> Idle: on_demand true
    [*] --> Connecting: on_demand false

    Idle --> Connecting: first viewer asks for codecs
    Connecting --> Running: login ok,<br/>SPS/PPS known
    Connecting --> Waiting: dial or login failed
    Waiting --> Connecting: after 1 s

    Running --> Waiting: EOF, error, or<br/>no packets for 20 s
    Running --> Draining: last viewer left<br/>(on-demand only)
    Draining --> Running: a viewer came back
    Draining --> Idle: no viewers for 20 s

    Idle --> [*]: stream opened by POST /stream<br/>is forgotten
```

- An **always-on** stream (`on_demand: false`) connects at start-up,
  reconnects forever and keeps the last GOP in memory, so a viewer sees
  a picture at once.
- An **on-demand** stream (`on_demand: true`) costs nothing while nobody
  watches. The first viewer waits for the TCP login and the next key
  frame.
- A stream opened by URL (`POST /stream`) is on-demand and is removed when
  idle, so arbitrary URLs do not accumulate.

## Fan-out and the GOP cache

```mermaid
flowchart LR
    src["DVRIP source<br/>whole frames"] --> W["stream worker"]
    W --> Q[("pubsub.Queue<br/>starts at a key frame<br/>max 1024 packets")]

    Q --> c1["cursor A<br/>at newest key frame"]
    Q --> c2["cursor B<br/>live"]
    Q --> c3["cursor C<br/>fell behind"]

    c1 --> p1["peer A"]
    c2 --> p2["peer B"]
    c3 -. "skips to the next<br/>key frame" .-> p3["peer C"]
```

- The worker writes every packet once into a `vdk av/pubsub` queue; each
  viewer reads it with its own cursor. Writing never waits for a viewer,
  so a slow browser cannot stall the recorder or the other viewers.
- The queue always begins at a key frame and holds the current GOP. A new
  viewer of an always-on stream starts there; if that key frame is older
  than 3 s the viewer starts at the next one instead, so it does not get a
  long burst that keeps it behind live.
- A viewer whose cursor is overtaken loses packets and resumes at the next
  key frame. It never decodes a picture with missing references, which is
  what makes green or smeared frames.

## A viewer's life

```mermaid
flowchart TD
    start(["POST /stream/receiver/name"]) --> lim{"max_viewers<br/>reached?"}
    lim -- yes --> r429["429 Too Many Requests"]
    lim -- no --> ans["muxer answers the offer"]
    ans --> conn{"peer connected<br/>within 30 s?"}
    conn -- no --> close
    conn -- yes --> sub["subscribe at a key frame"]
    sub --> fwd["Forward: copy packets<br/>skip tracks the browser<br/>cannot play"]
    fwd --> why{"stops when"}
    why --> e1["browser closed the peer"]
    why --> e2["no packet for 30 s"]
    why --> e3["recorder changed its track layout"]
    why --> e4["server shutdown"]
    e1 & e2 & e3 & e4 --> close["close muxer,<br/>release viewer slot"]
```

When the recorder only changes its parameter sets (new SPS/PPS after a
resolution change), they are handed to the muxer and the peer continues.
If the set of tracks changes, the peer is closed and the player
reconnects, which negotiates again.

## Network paths

WebRTC media does not go through the HTTP port. The recorder session is a
separate TCP connection, usually to port 34567, and does not use these
paths. Pick the setup that matches where the browsers are:

```mermaid
flowchart LR
    subgraph lan["Same LAN"]
        b1["browser"] -- "UDP, random port" --> s1["server"]
    end
```

```mermaid
flowchart LR
    subgraph inet["Internet, one forwarded port"]
        b2["browser"] -- "UDP or TCP 8443" --> nat["router<br/>forwards 8443"] --> s2["server<br/>webrtc_port: 8443<br/>ice_candidates: public IP"]
    end
```

```mermaid
flowchart LR
    subgraph relay["Strict networks"]
        b3["browser"] -- "TURN (UDP, TCP, TLS)" --> t["TURN server"] -- "UDP" --> s3["server<br/>ice_servers: turn:..."]
    end
```

- **LAN.** Nothing to configure. The server announces its interface
  addresses and the browser connects to one of them.
- **One port.** `webrtc_port` serves every peer on one UDP port and the
  same TCP port (ICE-TCP, for networks that block UDP). Forward that port
  and announce the public IP with `ice_candidates`. This is also the
  easiest Docker setup.
- **TURN.** For mobile carriers and corporate networks that allow neither.
  The TURN server in `ice_servers` is used by the server and sent to the
  player, so the browser uses it too.

HTTP tunnels such as ngrok or Cloudflare Tunnel carry the signalling, not
the media.

## Timeouts

| What | Value | Where |
|---|---|---|
| TCP connect to the recorder | 2 s | vdk `format/dvrip` (hard-coded) |
| Read and write deadline on that connection | 5 s | vdk `format/dvrip` (hard-coded) |
| Keep-alive interval | the recorder's `AliveInterval` | vdk `format/dvrip`, after login |
| `DialTimeout` and `ReadWriteTimeout` on the client options | set to 3 s, not read | vdk `format/dvrip` v0.0.32 ignores both fields |
| reconnect after a failure | 1 s | `relay.Options.RetryDelay` |
| source silent, reconnect | 20 s | `relay.Options.PacketTimeout` |
| on-demand stream idle, disconnect | 20 s | `relay.Options.IdleTimeout` |
| a viewer waits for codecs | 10 s | `relay.Options.CodecTimeout` |
| answer waits for ICE candidates | 1 s | vdk `webrtcv4.DefaultGatherTimeout` |
| peer must connect | 30 s | vdk `webrtcv4.Options.ConnectTimeout` |
| viewer gets no packets, close | 30 s | `server.Options.NoPacketTimeout` |
| player retries after an error | 3 s | `web/static/js/app.js` |

## Design rules

- **No transcoding, no cgo.** The binary is static (`CGO_ENABLED=0`) and
  cross-compiles everywhere Go does. Codecs a browser cannot play are
  reported (415) instead of converted.
- **No new protocol and no new WebRTC stack.** The session is vdk
  `av/relay`, the recorder client is vdk `format/dvrip`, the peer is vdk
  `webrtcv4` on pion v4. This module does not fork vdk.
- **The recorder is never slowed down by a viewer.** Fan-out is a ring
  buffer with independent cursors; nothing on the hot path blocks on a
  peer.
- **Errors reach the user.** Every failure has an HTTP status and a
  message that the player shows: 404, 415, 429, 502 with the recorder's
  error.
- **Small on purpose.** Recording, snapshots on the server, HLS, user
  accounts and RTSP belong to
  [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb),
  [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC), or a reverse proxy.
