[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · **Português (Brasil)** · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guia](doc/guide.md) · [API](doc/api.md) · [Configuração](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**Fluxo de mídia** · DVRIP → WebRTC · H.264 · G.711 A-law

Veja um canal do gravador no navegador ou vários na grade.

Câmeras DVRIP no navegador via WebRTC. Um binário pequeno em Go, sem
ffmpeg, sem GStreamer e sem transcodificar: o H.264 do gravador chega
ao navegador como está, com menos de um segundo de atraso.

> Câmeras RTSP: [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC).
> HLS, MSE, uma API REST e outros protocolos:
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Imagem na hora.** Câmeras sempre ligadas guardam o último GOP, e um
  espectador novo vê a imagem numa fração de segundo.
- **H.264** e áudio **G.711 A-law**, sem transcodificar. A sessão com o
  gravador é DVRIP sobre TCP.
- **Uma porta para a internet.** `webrtc_port` põe toda a mídia numa
  porta UDP e TCP; TURN para as redes mais fechadas.
- **Grade, incorporar, celular.** Todas as câmeras numa página, um
  player limpo para iframes, um layout que funciona no telefone.
- **Pequeno.** Um binário estático com a interface dentro, sem cgo e
  sem ffmpeg.

| Guia | Arquitetura | API |
|---|---|---|
| [instalação, rede, interface, incorporar, falhas](doc/guide.md) | [fluxo de dados, ciclo de vida e tempos](doc/architecture.md) | [sinalização com exemplos](doc/api.md) |

## Começo rápido

Go 1.26 ou mais novo (a cadeia oficial, não o gccgo).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# coloque a URL do gravador em config.json
go run .
```

Abra <http://127.0.0.1:8083>. A interface vai dentro do binário, então o
programa construído roda de qualquer diretório:

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

A mídia WebRTC sai por portas UDP escolhidas na hora. No Docker use
`--network host`, ou junte todos os espectadores numa porta com
`webrtc_port`, publique-a (`-p 8443:8443/udp -p 8443:8443/tcp`) e ponha
o IP do host em `ice_candidates`.

## Como funciona

```mermaid
flowchart LR
    cam["gravador"] -- "DVRIP" --> hub["stream.Hub<br/>uma sessão por câmera"]
    hub --> gop[("cache GOP")]
    gop --> p1["par WebRTC"] -- "SRTP" --> b1["navegador"]
    gop --> p2["par WebRTC"] -- "SRTP" --> b2["navegador"]
```

1. A página pergunta `GET /stream/codec/{name}` quais faixas o fluxo tem.
   Isso liga um fluxo sob demanda e espera os codecs (no H.264, até
   conhecer SPS e PPS).
2. O navegador manda a oferta SDP para `POST /stream/receiver/{name}`.
   O servidor responde; quando o par conecta, inscreve um espectador e
   copia pacotes para o par WebRTC.
3. Um espectador de uma câmera sempre ligada começa no último quadro-chave
   (o fluxo guarda o GOP), então a imagem aparece na hora. Um fluxo sob
   demanda começa no próximo quadro-chave. Quem atrasa perde pacotes e
   segue no quadro-chave seguinte: não mostra uma imagem quebrada e não
   segura os outros.
4. Quando o navegador sai, o par fecha e o espectador é liberado. Um
   fluxo sob demanda desliga do gravador se ninguém assistir por 20 s.
   Um fluxo sempre ligado reconecta para sempre.

A sequência, o ciclo de vida e a rede estão em
[doc/architecture.md](doc/architecture.md).

O código são quatro pacotes:

| Pacote | Função |
|---|---|
| `internal/config` | `config.json`: leitura, padrões, validação |
| `internal/dvrip` | adapta o vdk `format/dvrip` a uma fonte do relay |
| vdk `av/relay` | uma sessão por câmera, reconexão, repasse (vdk `av/pubsub`) |
| `internal/server` | páginas, API de sinalização, CORS, pacotes → vdk `webrtcv4` |

`main.go` liga tudo e trata as flags e o desligamento. O discador do
relay só fala RTSP, então o cliente DVRIP entra por `relay.Options.Dial`.
A forma da sessão é a do hub: inscrição, canal de pacotes, escrita no
`webrtcv4`.

## Configuração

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

| Chave | Sentido |
|---|---|
| `http_port` | endereço de escuta, `:8083` ou `127.0.0.1:8083` |
| `ice_servers` | URLs STUN/TURN. O servidor **e** o player usam as mesmas, então o TURN só se escreve aqui |
| `ice_username`, `ice_credential` | credenciais TURN |
| `ice_candidates` | IPs públicos a anunciar (ponte Docker, VM na nuvem, NAT 1:1) |
| `webrtc_port` | uma porta para cada espectador, UDP e TCP (ICE-TCP se o UDP estiver bloqueado). A porta a encaminhar no roteador ou publicar no Docker. Não junto com a faixa |
| `webrtc_port_min`, `webrtc_port_max` | faixa UDP da mídia, as duas ou nenhuma, min < max |
| `cross_origin_domains` | origens permitidas pelo CORS. Vazio: qualquer uma, sem credenciais |
| `url` | URL `dvrip://`. Codifique os caracteres especiais da senha (`@` → `%40`). Veja o [guia](doc/guide.md#camera-urls) |
| `on_demand` | conectar ao gravador só enquanto alguém assiste |
| `disable_audio` | não montar a faixa de áudio |
| `max_viewers` | navegadores ao mesmo tempo, 0 é sem limite; os demais recebem 429 |
| `udp` | aceito e ignorado. O cliente DVRIP do vdk usa sempre TCP |
| `insecure_tls` | aceito e ignorado. DVRIP não tem TLS |
| `debug` | passado ao cliente. Esta versão do cliente não imprime um rastreio do protocolo |

Chaves desconhecidas aparecem na subida. Sem arquivo, o servidor sobe
com flags: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. `-config path` escolhe o arquivo.

## API HTTP

| Pedido | Resposta |
|---|---|
| `GET /` | redireciona ao player do primeiro fluxo |
| `GET /stream/player/{name}` | página do player; `?embed=1` é o player limpo para um `<iframe>` |
| `GET /grid` | todas as câmeras numa página; `?streams=a,b` escolhe algumas |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, uma entrada por faixa reproduzível |
| `POST /stream/receiver/{name}` formulário `data` = oferta SDP em base64 | resposta SDP em base64 |
| `POST /stream` formulário `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` para qualquer URL DVRIP |

Códigos de erro e um exemplo no navegador: [doc/api.md](doc/api.md).

O erro volta com status e texto: 404 fluxo desconhecido, 400 oferta
ruim, 415 nenhuma faixa reproduzível, 502 gravador inalcançável (com o
erro do gravador). Para incorporar, um transceiver por faixa de
`/stream/codec`, a oferta em `/stream/receiver` e a resposta, como faz
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` conecta na URL que o cliente manda. Não o exponha numa
rede que não seja de confiança.

## Limites

- **Codecs.** O cliente DVRIP do vdk emite vídeo H.264 e G.711 A-law
  (PCMA). Não produz o resto. O muxer WebRTC também carrega H.265, PCMU
  e Opus quando uma fonte os oferece; este cliente não oferece. AAC, MP3
  e MJPEG precisam de transcodificação e ficam de fora. Um fluxo sem
  faixa reproduzível responde 415. Mude o gravador para H.264.
- **Perfil H.264.** Navegadores decodificam só 4:2:0. Quadros B e perfis
  estranhos travam ou ficam pretos; use baseline ou main sem quadros B
  quando a imagem falhar.
- **Transporte.** Uma sessão TCP até o gravador, porta 34567 salvo se a
  URL disser outra. `udp` e `insecure_tls` ficam para o arquivo ter as
  mesmas chaves, e não mudam a sessão.
- **Rede.** WebRTC precisa de um caminho UDP entre o navegador e o
  servidor. Na internet, atrás de NAT ou no Docker, use STUN, muitas
  vezes TURN, ou encaminhe `webrtc_port` e ponha o IP público em
  `ice_candidates`.

[doc/issues.md](doc/issues.md) diz o que esta versão muda em relação ao
programa antigo e o que falta no [vdk](https://github.com/deepch/vdk).

## Desenvolvimento

```bash
go test -race -short ./...   # testes de unidade
go test -race ./...          # mais os testes WebRTC de ponta a ponta
```

Esses testes sobem um cliente pion de verdade contra o servidor, também
pela única `webrtc_port`, em UDP e em TCP. Não abrem um gravador.

## Licença

MIT. Autores: [deepch](https://github.com/deepch) (streaming),
[vdalex25](https://github.com/vdalex25) (web).

## Início local · Go 1.26.0+

Use uma fonte de teste própria. Guarde as credenciais fora do repositório. Execute um servidor por vez. Substitua o exemplo pela sua fonte antes de compartilhar o serviço.

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### Configuração · [config.json](config.json)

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

Abra a página abaixo. Se não houver imagem, confira o primeiro quadro-chave, o codec e o firewall.

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

Use H.264 com quadros-chave frequentes. Com WebRTC, verifique o ICE mesmo quando o HTTP funcionar.

### Docker Compose · Linux

Crie a imagem localmente. O exemplo do Compose usa a rede do host no Linux. Use uma rede privada.

```sh
docker compose -f doc/compose.yaml up --build
```

Dentro do contêiner, o endereço de loopback aponta para o próprio contêiner. Para uma fonte no host, use um endereço acessível em uma cópia privada da configuração.

Na rede bridge, defina estes campos em server e informe um endereço acessível do host em ice_candidates. `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### Desenvolvimento

```sh
go test -short ./...
python3 .github/check_docs.py
```

Projetos relacionados · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
