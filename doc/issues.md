# What this version does, and what is still open

This repository had no open GitHub issues at the time of the rewrite.
The notes below are the behavior of the previous program (a flat
`package main`, gin, Bootstrap, jQuery, `webrtcv3`, and `dvrip.Dial`
with `OutgoingPacketQueue`) and what this version does about it. Some
items are fixed here, with the test that covers them. Some need a change
in [vdk](https://github.com/deepch/vdk), which this project does not
modify.

## Fixed

| Old behavior | What was wrong | Fix | Test |
|---|---|---|---|
| `go run *.go`, Go 1.16, templates read from disk | the binary needed `web/` next to it and an old toolchain | one `go run .` / `go build`, Go 1.26, UI embedded with `go:embed` | `TestEmbeddedWeb`, CI cross-compile |
| gin, Bootstrap, jQuery, `webrtcv3` | a stack the rest of the players no longer use | `net/http`, the shared CSS and JS, vdk `webrtcv4` | `TestPages`, `TestEndToEndWebRTC` |
| config path only by deleting `config.json` | flags were parsed in `init` and only when the file was missing | `-config path`, and flags when the default file is absent | `TestLoadConfigFromFile`, `TestLoadConfigFromFlags` |
| permanent redirect to the first camera | browsers cached the 301 | 302 | `TestPages` |
| no grid, no bare player | one camera per page | `/grid`, `/stream/player/{name}?embed=1` | `TestPages` |
| no viewer cap | every offer opened another peer | `max_viewers`, extra offers get 429 | `TestMaxViewers` |
| ICE servers stayed on the server | the page could not use the configured TURN | the same servers are rendered into the player | `TestPages`, `TestReceiverEndpoint` |
| a peer that failed kept its viewer | goroutines and slots leaked | a muxer error or a closed peer releases the viewer | `TestForwardStopsOnMuxerError`, `TestForwardStopsWhenPeerLeaves`, `TestEndToEndWebRTC` |
| `POST /stream` could fail without a JSON body | the caller saw an empty 500 | the error is JSON, including the first dial failure | `TestStreamByURL` |
| packets the muxer cannot send were still written | the peer died on an unsupported track | those packets are skipped; a stream with none answers 415 | `TestForwardSkipsUnsupportedTracks`, `TestCodecEndpoint` |
| silence was "no key frame for 20 s" | a long GOP looked like a dead camera | the hub treats any packet as liveness. The viewer timeout is also on any packet | vdk `av/relay` |
| one shared map for URL streams | concurrent `POST /stream` raced | the hub lock covers registration | `TestStreamByURLConcurrent` under `-race` |
| WebRTC ports were a range only | Docker and a home router had to publish a range | `webrtc_port` is one UDP port and the same TCP port | `TestEndToEndSinglePort` |
| CORS was `*` with credentials | browsers ignore credentials with `*` | an empty list is `*` without credentials; a list echoes the origin and allows credentials | `TestCORS` |
| client signals passed straight through | `format/dvrip`'s codec-update value equals the hub's stop | the adapter translates stop and codec-update | `TestCodecSignalIsNotAStop` |
| `Packet.Time` stayed 0 | `webrtcv4` would give every video frame one RTP timestamp | the adapter steps `Time` from `Duration` when the client did not advance it | `TestStamp` |

## Left open: missing in vdk

These need a change in [vdk](https://github.com/deepch/vdk). This module
does not patch it. If a build required a new export, it would stop
rather than grow a second client.

| What | What vdk is missing |
|---|---|
| `udp` | `format/dvrip` sends `TransMode: TCP` and has no UDP session. The key is parsed and ignored |
| `insecure_tls` | the client is plain TCP. There is no TLS to relax |
| `DialTimeout`, `ReadWriteTimeout` | the fields exist on `ClientOptions` and are set to 3 s here. v0.0.32 dials with a hard-coded 2 s and a 5 s deadline |
| `debug` | the field is stored and never read, so there is no protocol trace |
| Codecs | the client emits H.264 and G.711 A-law only. No H.265, no PCMU, no Opus, no AAC |
| Presentation time | `OutgoingPacketQueue` packets have `Duration` and `Time == 0`. The adapter invents a timeline from `Duration`; a real timestamp would belong in the client |
| `CodecData` | the client writes the slice from its monitor goroutine with no mutex. Readers synchronize only by seeing the signal first, which does not cover the next update |

## Left open: needs transcoding

The server forwards the recorder's packets as is. Browsers' WebRTC plays
H.264 with PCMA, PCMU or Opus. The DVRIP client only produces the first
video codec and A-law. Anything else needs a decoder and an encoder, in
Go only with cgo and ffmpeg. Change the recorder's encode settings, or
put a transcoder in front. H.265-only channels, AAC audio and MJPEG are
in this group.

## Left open: features outside this project

Kept small on purpose. [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb)
covers most of them for RTSP. [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC)
is the RTSP sibling of this player.

Per-camera accounts (put a reverse proxy with auth in front). Recording.
Server-side snapshots. A file or a plain RTP socket as a source. Push to
another server. Two-way audio. An ion-SFU. RTSP and RTSPS URLs.

## Not a bug in this project

| Report | Answer |
|---|---|
| No picture over the internet, or through ngrok | WebRTC needs a path between the browser and the server. Use STUN/TURN (`ice_servers`), or `webrtc_port` plus the public IP in `ice_candidates`. HTTP tunnels carry signalling only |
| Where do the user and password go? | In the URL. Percent-encode `@`, `:`, `#` and `/`. If both are omitted the client uses `admin` / `admin` |
| The port is missing and nothing connects | The client uses TCP 34567. Set the port in the URL when the recorder listens elsewhere |
| VLC plays the channel | VLC can transcode. This server does not. The channel has to be H.264, and G.711 A-law if you want audio |
| Delay of a second or two | The server keeps one GOP, not a long buffer. Delay is the recorder's I-frame interval plus the network. A viewer starts at a key frame |
