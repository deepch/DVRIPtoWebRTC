[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · **Español** · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guía](doc/guide.md) · [API](doc/api.md) · [Configuración](config.json) · [Compose](doc/compose.yaml) · [Descargas v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**Flujo multimedia** · DVRIP → WebRTC · H.264 · G.711 A-law

Mira un canal del grabador o abre la cuadrícula para ver varios.

Cámaras DVRIP en el navegador por WebRTC. Un binario pequeño de Go, sin
ffmpeg, sin GStreamer y sin transcodificar: el H.264 del grabador llega
al navegador tal cual, con menos de un segundo de latencia.

> Cámaras RTSP: [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC).
> HLS, MSE, una API REST y más protocolos:
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Arranque inmediato.** Las cámaras siempre conectadas guardan su
  último GOP, y un espectador nuevo tiene imagen en una fracción de segundo.
- **H.264** y audio **G.711 A-law**, sin transcodificar. La sesión con el
  grabador es DVRIP sobre TCP.
- **Un puerto hacia internet.** `webrtc_port` pone todo el medio en un
  puerto UDP y TCP; TURN para las redes más estrictas.
- **Rejilla, incrustar, móvil.** Todas las cámaras en una página, un
  reproductor desnudo para iframes, un diseño que funciona en el teléfono.
- **Pequeño.** Un binario estático con la interfaz dentro, sin cgo y sin
  ffmpeg.

| Guía | Arquitectura | API |
|---|---|---|
| [instalación, red, interfaz, incrustar, fallos](doc/guide.md) | [flujo de datos, ciclo de vida y tiempos](doc/architecture.md) | [señalización con ejemplos](doc/api.md) |

## Inicio rápido

Hace falta Go 1.26 o más nuevo (la cadena oficial, no gccgo).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# ponga la URL del grabador en config.json
go run .
```

Abra <http://127.0.0.1:8083>. La interfaz va dentro del binario, así que
el programa construido arranca desde cualquier directorio:

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

El medio WebRTC sale por puertos UDP elegidos al vuelo. Con Docker use
`--network host`, o junte a todos los espectadores en un puerto con
`webrtc_port`, publíquelo (`-p 8443:8443/udp -p 8443:8443/tcp`) y ponga
la IP del host en `ice_candidates`.

## Cómo funciona

```mermaid
flowchart LR
    cam["grabador"] -- "DVRIP" --> hub["stream.Hub<br/>una sesión por cámara"]
    hub --> gop[("caché GOP")]
    gop --> p1["par WebRTC"] -- "SRTP" --> b1["navegador"]
    gop --> p2["par WebRTC"] -- "SRTP" --> b2["navegador"]
```

1. La página pregunta `GET /stream/codec/{name}` qué pistas tiene el
   flujo. Eso arranca un flujo bajo demanda y espera los códecs (en
   H.264, hasta conocer SPS y PPS).
2. El navegador envía su oferta SDP a `POST /stream/receiver/{name}`. El
   servidor responde; cuando el par está conectado, suscribe un
   espectador y copia paquetes al par WebRTC.
3. Un espectador de una cámara siempre conectada empieza en el último
   fotograma clave (el flujo guarda su GOP), así que la imagen aparece
   al momento. Un flujo bajo demanda empieza en el siguiente fotograma
   clave. Quien se atrasa pierde paquetes y sigue en el próximo
   fotograma clave: no muestra una imagen rota y no frena a los demás.
4. Cuando el navegador se va, el par se cierra y el espectador se
   libera. Un flujo bajo demanda se desconecta del grabador si nadie
   mira durante 20 s. Uno siempre conectado reconecta sin parar.

La secuencia, el ciclo de vida y la red están en
[doc/architecture.md](doc/architecture.md).

El código son cuatro paquetes:

| Paquete | Tarea |
|---|---|
| `internal/config` | `config.json`: lectura, valores por defecto, validación |
| `internal/dvrip` | adapta vdk `format/dvrip` a una fuente del relay |
| vdk `av/relay` | una sesión por cámara, reconexión, reparto (vdk `av/pubsub`) |
| `internal/server` | páginas, API de señalización, CORS, paquetes → vdk `webrtcv4` |

`main.go` los une y atiende las banderas y el apagado. El marcador
incluido en relay solo habla RTSP, así que el cliente DVRIP entra por
`relay.Options.Dial`. La forma de la sesión es la del hub: suscripción,
canal de paquetes, escritura en `webrtcv4`.

## Configuración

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

| Clave | Significado |
|---|---|
| `http_port` | dirección de escucha, `:8083` o `127.0.0.1:8083` |
| `ice_servers` | URLs STUN/TURN. Las usa el servidor **y** el reproductor, así que TURN solo se escribe aquí |
| `ice_username`, `ice_credential` | credenciales TURN |
| `ice_candidates` | IPs públicas que anunciar (puente Docker, VM en la nube, NAT 1:1) |
| `webrtc_port` | un puerto para cada espectador, UDP y TCP (ICE-TCP si UDP está bloqueado). El puerto que se reenvía en el router o se publica en Docker. No junto con el rango |
| `webrtc_port_min`, `webrtc_port_max` | rango UDP del medio, los dos o ninguno, min < max |
| `cross_origin_domains` | orígenes permitidos por CORS. Vacío: cualquiera, sin credenciales |
| `url` | URL `dvrip://`. Codifique los caracteres especiales de la contraseña (`@` → `%40`). Vea la [guía](doc/guide.md#camera-urls) |
| `on_demand` | conectar al grabador solo mientras alguien mira |
| `disable_audio` | no preparar la pista de audio |
| `max_viewers` | navegadores a la vez, 0 es sin límite; los demás reciben 429 |
| `udp` | se acepta y se ignora. El cliente DVRIP de vdk siempre usa TCP |
| `insecure_tls` | se acepta y se ignora. DVRIP no tiene TLS |
| `debug` | se pasa al cliente. Esta versión del cliente no imprime una traza del protocolo |

Las claves desconocidas se avisan al arrancar. Sin archivo, el servidor
arranca con banderas: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. `-config path` elige el archivo.

## API HTTP

| Petición | Respuesta |
|---|---|
| `GET /` | redirección al reproductor del primer flujo |
| `GET /stream/player/{name}` | página del reproductor; `?embed=1` es el reproductor desnudo para un `<iframe>` |
| `GET /grid` | todas las cámaras en una página; `?streams=a,b` elige algunas |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, una entrada por pista reproducible |
| `POST /stream/receiver/{name}` formulario `data` = oferta SDP en base64 | respuesta SDP en base64 |
| `POST /stream` formulario `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` para cualquier URL DVRIP |

Códigos de error y un ejemplo en el navegador: [doc/api.md](doc/api.md).

El error vuelve con un estado y un texto: 404 flujo desconocido, 400
oferta mala, 415 ninguna pista reproducible, 502 grabador inalcanzable
(con el error del grabador). Para incrustar un flujo, un transceptor por
pista de `/stream/codec`, la oferta a `/stream/receiver` y la respuesta,
como hace [`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` conecta a la URL que envía el cliente. No lo exponga en
una red que no sea de confianza.

## Límites

- **Códecs.** El cliente DVRIP de vdk emite vídeo H.264 y G.711 A-law
  (PCMA). No produce otra cosa. El multiplexor WebRTC también puede
  llevar H.265, PCMU y Opus si una fuente los ofrece; este cliente no.
  AAC, MP3 y MJPEG necesitan transcodificación y quedan fuera. Un flujo
  sin pista reproducible responde 415. Pase el grabador a H.264.
- **Perfil H.264.** Los navegadores decodifican solo 4:2:0. Los fotogramas
  B y los perfiles raros se traban o se quedan en negro; use baseline o
  main sin fotogramas B cuando la imagen falle.
- **Transporte.** Una sesión TCP al grabador, puerto 34567 salvo que la
  URL ponga otro. `udp` e `insecure_tls` se conservan para que el archivo
  tenga las mismas claves, y no cambian la sesión.
- **Red.** WebRTC necesita un camino UDP entre el navegador y el servidor.
  Por internet, tras NAT o en Docker, hace falta STUN, a menudo TURN, o
  reenviar `webrtc_port` y poner la IP pública en `ice_candidates`.

[doc/issues.md](doc/issues.md) dice qué cambia esta versión respecto al
programa viejo y qué falta en [vdk](https://github.com/deepch/vdk).

## Desarrollo

```bash
go test -race -short ./...   # pruebas unitarias
go test -race ./...          # más las pruebas WebRTC de extremo a extremo
```

Esas pruebas levantan un cliente pion real contra el servidor, también
por el único `webrtc_port`, en UDP y en TCP. No abren un grabador.

## Licencia

MIT. Autores: [deepch](https://github.com/deepch) (streaming),
[vdalex25](https://github.com/vdalex25) (web).

## Inicio local · Go 1.26.0+

Usa una fuente de prueba propia. Guarda las credenciales fuera del repositorio. Ejecuta un solo servidor a la vez. Cambia la dirección del ejemplo por tu fuente antes de compartir el servicio.

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### Configuración · [config.json](config.json)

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

Abre la página indicada. Si no hay imagen, comprueba el primer fotograma clave, el códec y el cortafuegos.

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

Usa H.264 con fotogramas clave frecuentes. Con WebRTC comprueba ICE aunque HTTP funcione.

### Docker Compose · Linux

Construye la imagen localmente. El ejemplo de Compose usa la red del anfitrión en Linux. Usa una red privada.

```sh
docker compose -f doc/compose.yaml up --build
```

La dirección de bucle local dentro del contenedor apunta al propio contenedor. Para una fuente del anfitrión, indica una dirección accesible en una copia privada de la configuración.

En la red bridge, añade estos campos a server e indica una dirección accesible del anfitrión en ice_candidates. `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### Desarrollo

```sh
go test -short ./...
python3 .github/check_docs.py
```

Proyectos relacionados · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
