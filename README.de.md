[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · **Deutsch** · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Anleitung](doc/guide.md) · [API](doc/api.md) · [Konfiguration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**Medienfluss** · DVRIP → WebRTC · H.264 · G.711 A-law

Öffnen Sie einen Rekorderkanal im Browser oder mehrere in der Rasteransicht.

DVRIP-Kameras im Browser über WebRTC. Ein kleines Go-Binary, kein ffmpeg,
kein GStreamer, kein Transkodieren: H.264 vom Rekorder geht unverändert
an den Browser, mit weniger als einer Sekunde Verzögerung.

> RTSP-Kameras: [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC).
> HLS, MSE, eine REST-API und weitere Protokolle:
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Sofortbild.** Dauerhaft verbundene Kameras behalten ihre letzte GOP,
  ein neuer Zuschauer hat das Bild in einem Bruchteil einer Sekunde.
- **H.264** und **G.711 A-law**, ohne Transkodierung. Die Sitzung zum
  Rekorder ist DVRIP über TCP.
- **Ein Port ins Internet.** `webrtc_port` legt alle Medien auf einen
  UDP- und TCP-Port; TURN für die strengsten Netze.
- **Raster, Einbetten, Handy.** Alle Kameras auf einer Seite, ein nackter
  Player für iframes, ein Layout, das auf dem Telefon funktioniert.
- **Klein.** Ein statisches Binary mit der Oberfläche darin, kein cgo,
  kein ffmpeg.

| Anleitung | Architektur | API |
|---|---|---|
| [Installation, Netz, Oberfläche, Einbetten, Störungen](doc/guide.md) | [Datenfluss, Lebenszyklus, Timeouts](doc/architecture.md) | [Signalisierung mit Beispielen](doc/api.md) |

## Schnellstart

Go 1.26 oder neuer (die offizielle Toolchain, nicht gccgo).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# Rekorder-URL in config.json eintragen
go run .
```

Öffnen Sie <http://127.0.0.1:8083>. Die Oberfläche steckt im Binary, ein
gebautes Programm läuft aus jedem Verzeichnis:

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

WebRTC-Medien laufen über UDP-Ports, die zur Laufzeit gewählt werden.
Mit Docker `--network host` verwenden, oder alle Zuschauer mit
`webrtc_port` auf einen Port legen, den Port veröffentlichen
(`-p 8443:8443/udp -p 8443:8443/tcp`) und die IP des Hosts in
`ice_candidates` schreiben.

## Ablauf

```mermaid
flowchart LR
    cam["Rekorder"] -- "DVRIP" --> hub["stream.Hub<br/>eine Sitzung pro Kamera"]
    hub --> gop[("GOP-Cache")]
    gop --> p1["WebRTC-Peer"] -- "SRTP" --> b1["Browser"]
    gop --> p2["WebRTC-Peer"] -- "SRTP" --> b2["Browser"]
```

1. Die Player-Seite fragt `GET /stream/codec/{name}`, welche Spuren der
   Strom hat. Das startet einen Strom auf Abruf und wartet auf die
   Codecs (bei H.264, bis SPS und PPS bekannt sind).
2. Der Browser schickt sein SDP-Offer an `POST /stream/receiver/{name}`.
   Der Server antwortet; sobald der Peer steht, abonniert er einen
   Zuschauer und kopiert Pakete in den WebRTC-Peer.
3. Ein Zuschauer einer dauerhaften Kamera beginnt beim neuesten
   Schlüsselbild (der Strom behält seine letzte GOP), das Bild ist also
   sofort da. Ein Strom auf Abruf beginnt beim nächsten Schlüsselbild.
   Wer zurückfällt, verliert Pakete und setzt beim nächsten Schlüsselbild
   fort, zeigt also nie ein zerstörtes Bild und bremst die anderen nicht.
4. Geht der Browser weg, wird der Peer geschlossen und der Zuschauer
   freigegeben. Ein Strom auf Abruf trennt sich vom Rekorder, wenn 20 s
   niemand zugesehen hat. Ein dauerhafter Strom verbindet sich immer
   wieder.

Folge, Lebenszyklus und Netz stehen in
[doc/architecture.md](doc/architecture.md).

Vier Pakete:

| Paket | Aufgabe |
|---|---|
| `internal/config` | `config.json`: lesen, Vorgaben, Prüfung |
| `internal/dvrip` | passt vdk `format/dvrip` an eine Relay-Quelle an |
| vdk `av/relay` | eine Sitzung pro Kamera, Neuverbindung, Verteilung (vdk `av/pubsub`) |
| `internal/server` | Seiten, Signalisierung, CORS, Pakete → vdk `webrtcv4` |

`main.go` verdrahtet sie und behandelt Flags und das Herunterfahren.
Der eingebaute Dialer von relay spricht nur RTSP, der DVRIP-Client hängt
deshalb an `relay.Options.Dial`. Die Sitzung hat die Form des Hubs:
abonniert, Paketkanal, Schreiben nach `webrtcv4`.

## Konfiguration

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

| Schlüssel | Bedeutung |
|---|---|
| `http_port` | Lauschadresse, `:8083` oder `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN-URLs. Server **und** Player nutzen sie, TURN steht nur hier |
| `ice_username`, `ice_credential` | TURN-Zugangsdaten |
| `ice_candidates` | öffentliche IPs, die angekündigt werden (Docker-Bridge, Cloud-VM, 1:1-NAT) |
| `webrtc_port` | ein Port für jeden Zuschauer, UDP und TCP (ICE-TCP, wenn UDP gesperrt ist). Der eine Port für den Router oder Docker. Nicht zusammen mit dem Bereich |
| `webrtc_port_min`, `webrtc_port_max` | UDP-Bereich für Medien, beide oder keiner, min < max |
| `cross_origin_domains` | erlaubte CORS-Origins. Leer: jeder Origin, ohne Zugangsdaten |
| `url` | `dvrip://`-URL. Sonderzeichen im Passwort prozent-kodieren (`@` → `%40`). Siehe [Anleitung](doc/guide.md#camera-urls) |
| `on_demand` | nur verbinden, solange jemand zuschaut |
| `disable_audio` | die Audiospur nicht aufsetzen |
| `max_viewers` | gleichzeitige Browser, 0 heißt ohne Grenze; weitere bekommen 429 |
| `udp` | wird gelesen und ignoriert. Der DVRIP-Client in vdk nutzt immer TCP |
| `insecure_tls` | wird gelesen und ignoriert. DVRIP hat kein TLS |
| `debug` | geht an den Client. Diese Version druckt keine Protokollspur |

Unbekannte Schlüssel werden beim Start gemeldet. Ohne Datei startet der
Server mit Flags: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. `-config path` wählt die Datei.

## HTTP-API

| Anfrage | Antwort |
|---|---|
| `GET /` | Weiterleitung zum Player des ersten Stroms |
| `GET /stream/player/{name}` | Player-Seite; `?embed=1` ist der nackte Player für ein `<iframe>` |
| `GET /grid` | jede Kamera auf einer Seite; `?streams=a,b` wählt welche |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, ein Eintrag je abspielbarer Spur |
| `POST /stream/receiver/{name}` Formular `data` = Base64-SDP-Offer | Base64-SDP-Answer |
| `POST /stream` Formular `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` für jede DVRIP-URL |

Fehlercodes und ein Browser-Beispiel: [doc/api.md](doc/api.md).

Fehler kommen mit Status und Text zurück: 404 unbekannter Strom, 400
schlechtes Offer, 415 keine abspielbare Spur, 502 Rekorder nicht
erreichbar (mit dessen Fehler). Zum Einbetten je einen Transceiver pro
Spur aus `/stream/codec`, das Offer an `/stream/receiver`, die Answer
setzen, so wie [`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` verbindet sich zu der URL, die der Client schickt. Nicht
in ein nicht vertrauenswürdiges Netz stellen.

## Grenzen

- **Codecs.** Der DVRIP-Client in vdk liefert H.264 und G.711 A-law
  (PCMA). Mehr erzeugt er nicht. Der WebRTC-Muxer kann auch H.265, PCMU
  und Opus tragen, wenn eine Quelle sie anbietet; dieser Client tut das
  nicht. AAC, MP3 und MJPEG brauchen Transkodierung und liegen außerhalb.
  Ein Strom ohne abspielbare Spur antwortet 415. Den Rekorder auf H.264
  stellen.
- **H.264-Profil.** Browser dekodieren nur 4:2:0. B-Frames und ungewöhnliche
  Profile ruckeln oder bleiben schwarz; am Rekorder Baseline oder Main
  ohne B-Frames wählen, wenn das Bild falsch ist.
- **Transport.** Eine TCP-Sitzung zum Rekorder, Port 34567, sofern die URL
  keinen anderen nennt. `udp` und `insecure_tls` bleiben, damit die
  Konfiguration dieselben Schlüssel hat, und ändern die Sitzung nicht.
- **Netz.** WebRTC braucht einen UDP-Weg zwischen Browser und Server.
  Über das Internet, hinter NAT oder in Docker: STUN, oft TURN, oder
  `webrtc_port` am Router weiterleiten und die öffentliche IP in
  `ice_candidates`.

[doc/issues.md](doc/issues.md) sagt, was diese Version gegenüber dem alten
Programm ändert und was in [vdk](https://github.com/deepch/vdk) fehlt.

## Entwicklung

```bash
go test -race -short ./...   # Modultests
go test -race ./...          # plus die WebRTC-End-zu-End-Tests
```

Die End-zu-End-Tests fahren einen echten pion-Client gegen den Server,
auch über den einen `webrtc_port`, UDP und TCP. Sie öffnen keinen Rekorder.

## Lizenz

MIT. Autoren: [deepch](https://github.com/deepch) (Streaming),
[vdalex25](https://github.com/vdalex25) (Web).

## Lokaler Start · Go 1.26.0+

Verwenden Sie eine eigene Testquelle. Speichern Sie Zugangsdaten außerhalb des Repositorys. Starten Sie jeweils nur einen Server. Ersetzen Sie die Beispieladresse vor der Freigabe durch Ihre eigene Quelle.

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### Konfiguration · [config.json](config.json)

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

Öffnen Sie die unten angegebene Seite. Prüfen Sie bei fehlendem Bild das erste Schlüsselbild, die Codec-Unterstützung und die Firewall.

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

Verwenden Sie H.264 mit kurzen Schlüsselbildabständen. Prüfen Sie bei WebRTC auch dann ICE, wenn HTTP funktioniert.

### Docker Compose · Linux

Bauen Sie das Image lokal. Das Compose-Beispiel nutzt unter Linux das Hostnetzwerk. Verwenden Sie ein privates Netz.

```sh
docker compose -f doc/compose.yaml up --build
```

Im Container verweist die Loopback-Adresse auf den Container selbst. Für eine Quelle auf dem Host tragen Sie eine erreichbare Adresse in eine private Konfigurationskopie ein.

Setzen Sie im Bridge-Modus diese Felder unter server und tragen Sie eine erreichbare Hostadresse in ice_candidates ein. `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### Entwicklung

```sh
go test -short ./...
python3 .github/check_docs.py
```

Verwandte Projekte · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
