# User guide

Everything needed to run DVRIPtoWebRTC: install, configure for your
network, use the web UI, embed a camera in your own page and fix common
problems. How it works inside is in [architecture.md](architecture.md),
the HTTP endpoints in [api.md](api.md).

- [Install](#install)
- [First run without a recorder](#first-run-without-a-recorder)
- [Camera URLs](#camera-urls)
- [Configuration recipes](#configuration-recipes)
- [The web UI](#the-web-ui)
- [Embedding a camera](#embedding-a-camera)
- [Running in production](#running-in-production)
- [Troubleshooting](#troubleshooting)

## Install

### From source

Go 1.26 or newer, the official toolchain (gccgo does not work).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
go run .                      # uses ./config.json
```

The web UI is embedded, so the built binary runs from any directory and
needs nothing next to it:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc/config.json
```

Cross-compile for a Raspberry Pi, a NAS or Windows the usual Go way:

```bash
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o dvriptowebrtc-arm64 .
GOOS=linux   GOARCH=arm   GOARM=7 CGO_ENABLED=0 go build -o dvriptowebrtc-armv7 .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o dvriptowebrtc.exe .
```

On Windows `build.cmd` builds both `windows/386` and `windows/amd64`.

### Docker

```bash
docker build -t dvriptowebrtc .
docker run -d --name dvriptowebrtc --network host \
  -v $PWD/config.json:/app/config.json dvriptowebrtc
```

`--network host` is the simplest choice: WebRTC picks UDP ports at
runtime. With a bridge network, put all peers on one port instead:

```json
{ "server": { "http_port": ":8083", "webrtc_port": 8443, "ice_candidates": ["192.168.1.20"] } }
```

```bash
docker run -d --name dvriptowebrtc \
  -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp \
  -v $PWD/config.json:/app/config.json dvriptowebrtc
```

`ice_candidates` is the address browsers can reach: the Docker host's LAN
IP, or the public IP when watching from the internet. The recorder is
reached by the server over TCP, so the container also needs a route to
the recorder. `--network host` gives it that route. On a bridge network,
publish nothing for port 34567: the server dials out.

Docker Compose:

```yaml
services:
  dvriptowebrtc:
    build: .
    restart: unless-stopped
    ports:
      - "8083:8083"
      - "8443:8443/udp"
      - "8443:8443/tcp"
    volumes:
      - ./config.json:/app/config.json:ro
```

### Without a config file

When `config.json` does not exist (and `-config` is not given), the server
starts from flags with no configured cameras; any DVRIP URL can still be
played from the URL bar.

```bash
./dvriptowebrtc -listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:stun.l.google.com:19302
```

## First run without a recorder

This tree does not include a fake recorder, and the tests never open one.
With no streams in the file, or with no `config.json` at all, the process
still listens and the page says *No streams*. Paste a URL only when you
have a recorder to point at.

A URL that does not connect is a 502 in the player, with the dial error
under the picture, and the server keeps running. That is the check that
HTTP and the player are up. It does not need a camera.

## Camera URLs

```text
dvrip://127.0.0.1:34567/Main
```

| Piece | Default | Meaning |
|---|---|---|
| user, password | `admin` / `admin` | login. The client fills these in when the URL omits them |
| host | required | recorder address |
| port | `34567` | TCP port, added when the URL has none |
| path | sent as `StreamType` | `Main` is the usual main stream, `Extra` the usual sub stream |

```text
dvrip://192.168.1.10/Main
dvrip://192.168.1.10/Extra
dvrip://127.0.0.1:34567/Main
```

Credentials go into the URL. Percent-encode special characters in the
password: `@` → `%40`, `:` → `%3A`, `#` → `%23`, `/` → `%2F`.

The path is not a file. It is the stream name the client sends in the
monitor request. Recorders that speak this protocol (many of them sold
under XMeye-style firmware) use `Main` and `Extra`. If a channel stays
black with a 502 that says the codecs never became ready, try the other
name.

Prefer the **sub stream** (`Extra`) for grids and phones: it is smaller,
starts faster and decodes on any device.

`udp` and `insecure_tls` in the config do not change this URL. The client
always dials TCP and the protocol has no TLS.

## Configuration recipes

The full key reference is in the [README](../README.md#configuration).

### Home LAN

```json
{
  "server": { "http_port": ":8083" },
  "streams": {
    "front-door": { "url": "dvrip://127.0.0.1/Main" },
    "garage":     { "url": "dvrip://127.0.0.1/Extra", "on_demand": true }
  }
}
```

`front-door` stays connected and opens instantly. `garage` connects only
while someone watches.

### Watching from the internet

1. Forward TCP 8083 (the page) and UDP+TCP 8443 (media) on the router to
   the server. Better: put the page behind a reverse proxy with TLS and a
   password, see [below](#behind-a-reverse-proxy).
2. Configure the one media port and the public address:

```json
{
  "server": {
    "http_port": ":8083",
    "webrtc_port": 8443,
    "ice_candidates": ["203.0.113.7"]
  }
}
```

The recorder stays on the LAN. Only the browser's WebRTC path is
forwarded. With a dynamic public IP, use a TURN server instead, or update
`ice_candidates` when it changes.

### Mobile networks and strict firewalls

Some carriers and offices allow neither inbound UDP nor arbitrary TCP.
Run a TURN server ([coturn](https://github.com/coturn/coturn)) reachable
on 443 and add it:

```json
{
  "server": {
    "ice_servers": ["stun:turn.example.com:3478", "turn:turn.example.com:443?transport=tcp"],
    "ice_username": "camera",
    "ice_credential": "long-random-password"
  }
}
```

The same servers are sent to the player, so the TURN server only has to
be configured here.

### Many viewers on a weak uplink

Each viewer receives its own copy of the stream. Limit the busiest
cameras and point them at the sub stream:

```json
{
  "streams": {
    "lobby": {
      "url": "dvrip://127.0.0.1/Extra",
      "max_viewers": 5
    }
  }
}
```

The sixth browser gets `429` and the player says *Too many viewers*.

### Recorders without useful audio

```json
{ "streams": { "yard": { "url": "dvrip://127.0.0.1/Main", "disable_audio": true } } }
```

The audio track is not set up. The client also skips G.711 packets when
this is set.

## The web UI

<p align="center">
  <img src="img/desktop-player.jpg" alt="Player with the camera list" width="100%">
</p>

**Player** (`/stream/player/{name}`, and `/` redirects to the first
camera). The camera list is on the left (a scrolling row on phones). The
badge shows `CONNECTING`, `LIVE` or `OFFLINE`; under the picture are the
resolution, the tracks, the bitrate and the ICE state. Hovering the
picture shows three buttons: save a snapshot (PNG, taken in the browser),
picture-in-picture and fullscreen. *Connection log* lists every step of
the connection, useful when something fails.

The URL bar plays any DVRIP URL without adding it to the config (press
`/` to focus it). Such streams are on-demand and forgotten when closed.

<p align="center">
  <img src="img/desktop-grid.jpg" alt="All cameras on one page" width="100%">
</p>

**Grid** (`/grid`, the *All cameras* link, shown when there are two or
more). Every camera at once, two per row on laptops, three on large
screens. `/grid?streams=front-door,garage` shows only those. Each tile is
an independent player; *Open* goes to the full player.

<p align="center">
  <img src="img/mobile-player.jpg" alt="Player on a phone" width="32%">
  &nbsp;
  <img src="img/mobile-grid.jpg" alt="Grid on a phone" width="32%">
</p>

**Phones.** The layout collapses to one column. The player buttons are
always visible (there is no hover), and the video plays inline, muted, so
mobile browsers allow autoplay.

<p align="center">
  <img src="img/desktop-error.jpg" alt="The player showing a camera error" width="100%">
</p>

**Errors** are shown in the player with the server's message. The player
retries every 3 seconds; *Retry now* skips the wait.

## Embedding a camera

### An iframe

The bare player, without header, list and log:

```html
<iframe src="http://192.168.1.20:8083/stream/player/front-door?embed=1"
        style="width: 640px; aspect-ratio: 16 / 9; border: 0"
        allow="autoplay; fullscreen; picture-in-picture"></iframe>
```

### Your own player

A minimal page that plays a camera with the [HTTP API](api.md). Serve it
from another origin by listing that origin in `cross_origin_domains`.

```html
<video id="v" autoplay muted playsinline controls></video>
<script>
const server = 'http://192.168.1.20:8083';
const name = 'front-door';

async function play() {
  // 1. Which tracks does the recorder have?
  const tracks = await (await fetch(`${server}/stream/codec/${name}`)).json();

  // 2. Receive-only peer with one transceiver per track.
  const pc = new RTCPeerConnection();
  for (const t of tracks) pc.addTransceiver(t.Type, { direction: 'recvonly' });
  pc.ontrack = (e) => {
    const v = document.getElementById('v');
    v.srcObject ??= new MediaStream();
    v.srcObject.addTrack(e.track);
  };

  // 3. Offer, wait for ICE gathering, send it base64-encoded.
  await pc.setLocalDescription(await pc.createOffer());
  await new Promise((ok) => {
    if (pc.iceGatheringState === 'complete') return ok();
    pc.onicegatheringstatechange = () => pc.iceGatheringState === 'complete' && ok();
    setTimeout(ok, 2000);
  });
  const res = await fetch(`${server}/stream/receiver/${name}`, {
    method: 'POST',
    body: new URLSearchParams({ data: btoa(pc.localDescription.sdp) }),
  });
  if (!res.ok) throw new Error(`${res.status}: ${await res.text()}`);

  // 4. Apply the answer; media starts flowing.
  await pc.setRemoteDescription({ type: 'answer', sdp: atob(await res.text()) });
}
play().catch(console.error);
</script>
```

[`web/static/js/app.js`](../web/static/js/app.js) is the full version with
retries, statistics and error display.

## Running in production

### systemd

```ini
# /etc/systemd/system/dvriptowebrtc.service
[Unit]
Description=DVRIPtoWebRTC
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/dvriptowebrtc -config /etc/dvriptowebrtc/config.json
Restart=always
RestartSec=2
DynamicUser=yes
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now dvriptowebrtc
journalctl -u dvriptowebrtc -f
```

The server shuts down cleanly on `SIGINT`/`SIGTERM`: it stops accepting
requests, closes the peers and the recorder sessions within 5 seconds.

### Behind a reverse proxy

DVRIPtoWebRTC has no user accounts. To publish it, put it behind a proxy
that adds TLS and authentication, and keep `http_port` on localhost. Only
signalling goes through the proxy; media still uses `webrtc_port`.

```nginx
server {
    listen 443 ssl;
    server_name cams.example.com;
    ssl_certificate     /etc/letsencrypt/live/cams.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/cams.example.com/privkey.pem;

    auth_basic           "Cameras";
    auth_basic_user_file /etc/nginx/cams.htpasswd;

    location / {
        proxy_pass http://127.0.0.1:8083;
        proxy_set_header Host $host;
    }
}
```

Caddy does the same in three lines:

```
cams.example.com {
    basicauth { admin <bcrypt-hash> }
    reverse_proxy 127.0.0.1:8083
}
```

`POST /stream` connects to any URL a client sends. Behind a proxy with
authentication that is fine; never expose it on an untrusted network
without one.

## Troubleshooting

Open *Connection log* under the player first: it shows which step failed.
`"debug": true` is accepted for compatibility. The current
vdk `format/dvrip` does not print a protocol trace for it.

| Symptom | Cause | Fix |
|---|---|---|
| `502` *stream codecs are not ready: dial tcp …:34567: connection refused* | wrong IP or port, recorder off | the URL's port, or 34567 when it is omitted. The server dials TCP out |
| `502` *unexpected status code* | wrong user or password, or a special character that was not percent-encoded | put credentials in the URL; encode `@`, `:`, `#`, `/` |
| `502` and the codecs never become ready | the path is not a stream this recorder serves, or the stream is not H.264 | try `/Main` and `/Extra` |
| `415` *no track a browser can play* | the recorder is not sending H.264 (or only an audio codec this client does not emit) | switch the channel to H.264. `disable_audio` if you only want video |
| `429` *Too many viewers* | `max_viewers` reached | raise the limit or use the sub stream |
| ICE state stays `checking`, then `failed` | no network path for media | LAN: firewall on the server; internet: `webrtc_port` + `ice_candidates`, or TURN |
| works on the LAN, not over the internet or ngrok | media does not go through HTTP tunnels | see [Watching from the internet](#watching-from-the-internet) |
| black picture, or a single frozen frame | profile the browser cannot decode, or timestamps stuck at zero | H.264 4:2:0, no B-frames. A build that skips the time adapter would freeze; this one advances `Time` from `Duration` |
| stutter | B-frames or a GOP longer than the browser can hold | disable B-frames on the recorder; shorten the I-frame interval |
| long wait before the first picture | on-demand stream plus a long GOP | `on_demand: false`, or an I-frame interval of 1–2 s |
| `udp: true` or `insecure_tls: true` changes nothing | the client has no UDP and no TLS | leave them false. The session is TCP |

Still stuck? Open an issue with the *Connection log*, the server log and
the recorder model; see [issues.md](issues.md) for what is already known.

## Binary version

Download the archive for your platform from [v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0), extract it and run `./dvriptowebrtc -version` in the extracted directory. This guide follows the default branch.
