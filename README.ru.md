[English](README.md) · **Русский** · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · [日本語](README.ja.md)

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Руководство](doc/guide.md) · [API](doc/api.md) · [Конфигурация](config.json) · [Compose](doc/compose.yaml) · [Загрузки v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**Путь медиаданных** · DVRIP → WebRTC · H.264 · G.711 A-law

Смотрите канал регистратора в браузере или откройте сетку каналов.

Камеры DVRIP в браузере через WebRTC. Один небольшой бинарник на Go, без
ffmpeg, без GStreamer и без перекодирования: H.264 с регистратора уходит
в браузер как есть, с задержкой меньше секунды.

> Камеры RTSP — в [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC).
> HLS, MSE, REST API и другие протоколы — в
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Быстрый старт картинки.** Постоянно подключённая камера хранит
  последнюю GOP, и новый зритель получает кадр за долю секунды.
- **H.264** и звук **G.711 A-law** без перекодирования. Сессия с
  регистратором — DVRIP по TCP.
- **Один порт в интернет.** `webrtc_port` собирает всё медиа на одном
  UDP- и TCP-порту; для самых закрытых сетей есть TURN.
- **Сетка, встраивание, телефон.** Все камеры на одной странице, голый
  плеер для iframe, вёрстка, которая живёт на телефоне.
- **Мало.** Один статический бинарник с интерфейсом внутри, без cgo и
  без ffmpeg.

| Руководство | Архитектура | API |
|---|---|---|
| [установка, сеть, интерфейс, встраивание, неполадки](doc/guide.md) | [схемы потока, жизненного цикла и таймаутов](doc/architecture.md) | [сигнальные запросы с примерами](doc/api.md) |

## Быстрый старт

Нужен Go 1.26 или новее (официальный тулчейн, не gccgo).

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# впишите адрес регистратора в config.json
go run .
```

Откройте <http://127.0.0.1:8083>. Веб-интерфейс вшит в бинарник, поэтому
собранный файл запускается из любого каталога:

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

Медиа WebRTC идёт по UDP-портам, которые выбираются при запуске. В Docker
используйте `--network host` либо соберите всех зрителей на одном порту
через `webrtc_port`, опубликуйте его (`-p 8443:8443/udp -p 8443:8443/tcp`)
и запишите IP хоста в `ice_candidates`.

## Как это устроено

```mermaid
flowchart LR
    cam["регистратор"] -- "DVRIP" --> hub["stream.Hub<br/>одна сессия на камеру"]
    hub --> gop[("кэш GOP")]
    gop --> p1["WebRTC peer"] -- "SRTP" --> b1["браузер"]
    gop --> p2["WebRTC peer"] -- "SRTP" --> b2["браузер"]
```

1. Страница плеера спрашивает `GET /stream/codec/{name}`, какие дорожки
   есть у потока. Для камеры по запросу это запускает сессию и ждёт
   кодеки (для H.264 — пока не известны SPS и PPS).
2. Браузер шлёт SDP-offer на `POST /stream/receiver/{name}`. Сервер
   отвечает; когда peer подключён, он подписывает зрителя на поток и
   копирует пакеты в WebRTC.
3. Зритель постоянно подключённой камеры начинает с последнего ключевого
   кадра (поток хранит последнюю GOP), поэтому картинка появляется сразу.
   Камера по запросу начинает со следующего ключевого кадра. Зритель,
   который отстал, теряет пакеты и продолжается со следующего ключевого
   кадра: битая картинка не показывается, остальные зрители не
   замедляются.
4. Когда браузер уходит, peer закрывается и зритель освобождается.
   Поток по запросу отключается от регистратора, если 20 с никого не
   было. Постоянный поток переподключается всегда.

Схемы последовательности, жизненного цикла и сети — в
[doc/architecture.md](doc/architecture.md).

Код — четыре пакета:

| Пакет | Задача |
|---|---|
| `internal/config` | `config.json`: разбор, значения по умолчанию, проверка |
| `internal/dvrip` | адаптирует vdk `format/dvrip` к источнику relay |
| vdk `av/relay` | одна сессия на камеру, переподключение, раздача зрителям (vdk `av/pubsub`) |
| `internal/server` | страницы, сигнальный API, CORS, пакеты → мультиплексор vdk `webrtcv4` |

`main.go` собирает их вместе и обрабатывает флаги и остановку. Встроенный
наборщик relay говорит только на RTSP, поэтому клиент DVRIP подключён
через `relay.Options.Dial`. Форма сессии та же, что у hub: подписка,
канал пакетов, запись в `webrtcv4`.

## Конфигурация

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

| Ключ | Смысл |
|---|---|
| `http_port` | адрес прослушивания, `:8083` или `127.0.0.1:8083` |
| `ice_servers` | URL STUN/TURN. Их использует и сервер, **и** плеер, поэтому TURN достаточно прописать здесь |
| `ice_username`, `ice_credential` | учётные данные TURN |
| `ice_candidates` | публичные IP, которые надо объявить (мост Docker, облачная ВМ, NAT 1:1) |
| `webrtc_port` | один порт на всех зрителей, UDP и TCP (ICE-TCP, если UDP закрыт). Его пробрасывают на роутере или публикуют из Docker. Вместе с диапазоном не задаётся |
| `webrtc_port_min`, `webrtc_port_max` | диапазон UDP-портов медиа, оба или ни одного, min < max |
| `cross_origin_domains` | origin, которым разрешён CORS. Пусто: любой origin, без учётных данных |
| `url` | URL `dvrip://`. Спецсимволы в пароле кодируйте (`@` → `%40`). См. [руководство](doc/guide.md#camera-urls) |
| `on_demand` | подключаться к регистратору только пока кто-то смотрит |
| `disable_audio` | не поднимать звуковую дорожку |
| `max_viewers` | сколько браузеров смотрят сразу, 0 — без предела; остальные получают 429 |
| `udp` | принимается и игнорируется. Клиент DVRIP в vdk всегда использует TCP |
| `insecure_tls` | принимается и игнорируется. У DVRIP нет TLS |
| `debug` | передаётся клиенту. Эта версия клиента не печатает трассу протокола |

Неизвестные ключи сообщаются при старте. Без файла конфигурации сервер
стартует с флагами: `-listen :8083 -udp_min 50000 -udp_max 50100
-ice_server stun:...`. Файл выбирает `-config path`.

## HTTP API

| Запрос | Ответ |
|---|---|
| `GET /` | перенаправление на плеер первого потока |
| `GET /stream/player/{name}` | страница плеера; `?embed=1` — голый плеер для `<iframe>` |
| `GET /grid` | все камеры на одной странице; `?streams=a,b` выбирает часть |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`, по элементу на проигрываемую дорожку |
| `POST /stream/receiver/{name}` форма `data` = SDP-offer в base64 | SDP-answer в base64 |
| `POST /stream` форма `url`, `sdp64` | `{"tracks":["video"],"sdp64":"..."}` для любого URL DVRIP |

Коды ошибок и пример в браузере: [doc/api.md](doc/api.md).

Ошибка возвращается со статусом и текстом: 404 — нет такого потока,
400 — плохой offer, 415 — нет проигрываемой дорожки, 502 — регистратор
недоступен (с его ошибкой). Чтобы встроить поток в свою страницу,
добавьте по одному transceiver на дорожку из `/stream/codec`, отправьте
offer на `/stream/receiver` и установите answer, как это делает
[`web/static/js/app.js`](web/static/js/app.js).

`POST /stream` подключается к любому URL, который прислал клиент. Не
открывайте его в недоверенную сеть.

## Ограничения

- **Кодеки.** Клиент DVRIP в vdk отдаёт видео H.264 и G.711 A-law (PCMA).
  Остального он не производит. Мультиплексор WebRTC умеет ещё H.265, PCMU
  и Opus, если источник их дал; этот клиент не даёт. AAC, MP3 и MJPEG
  требуют перекодирования и вне задачи. Поток без проигрываемой дорожки
  отвечает 415. Переключите регистратор на H.264.
- **Профиль H.264.** Браузеры декодируют только 4:2:0. B-кадры и редкие
  профили дают дёрганье или чёрный экран; если картинка плохая, выберите
  на регистраторе baseline или main без B-кадров.
- **Транспорт.** Одна TCP-сессия к регистратору, порт 34567, если URL не
  задал другой. `udp` и `insecure_tls` оставлены, чтобы у файла
  конфигурации были те же ключи, и на сессию не влияют.
- **Сеть.** WebRTC нужен UDP-путь между браузером и сервером. Через
  интернет, за NAT или в Docker нужны STUN, часто TURN, либо
  проброшенный `webrtc_port` и публичный IP в `ice_candidates`.

[doc/issues.md](doc/issues.md) перечисляет, что эта версия меняет
относительно старой программы и чего не хватает в
[vdk](https://github.com/deepch/vdk).

## Разработка

```bash
go test -race -short ./...   # модульные тесты
go test -race ./...          # плюс сквозные тесты WebRTC
```

Сквозные тесты гоняют настоящий клиент pion против сервера, в том числе
через один `webrtc_port`, по UDP и по TCP. Регистратор они не открывают.

## Лицензия

MIT. Авторы: [deepch](https://github.com/deepch) (стриминг),
[vdalex25](https://github.com/vdalex25) (веб).

## Локальный запуск · Go 1.26.0+

Используйте свой тестовый источник. Храните пароли вне рабочей копии. Запускайте по одному серверу. Перед совместным использованием замените пример адресом своего источника.

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### Конфигурация · [config.json](config.json)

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

Откройте страницу ниже. Если нет изображения, проверьте первый ключевой кадр, поддержку кодека и правила брандмауэра.

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

Выберите H.264 с коротким интервалом ключевых кадров. Для WebRTC проверьте ICE, даже если HTTP работает.

### Docker Compose · Linux

Соберите образ локально. Пример Compose использует сеть хоста в Linux. Работайте в частной сети.

```sh
docker compose -f doc/compose.yaml up --build
```

В контейнере локальный адрес ведёт в сам контейнер. Для источника на хосте укажите доступный адрес в отдельной копии конфигурации.

Для сети bridge задайте эти поля в server и укажите доступный адрес хоста в ice_candidates. `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### Разработка

```sh
go test -short ./...
python3 .github/check_docs.py
```

Связанные проекты · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
