[English](README.md) · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · **日本語**

# DVRIPtoWebRTC

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[ガイド](doc/guide.md) · [API](doc/api.md) · [設定](config.json) · [Compose](doc/compose.yaml) · [ダウンロード v1.0.0](https://github.com/deepch/DVRIPtoWebRTC/releases/tag/v1.0.0) (`./dvriptowebrtc -version`)

**メディアの流れ** · DVRIP → WebRTC · H.264 · G.711 A-law

レコーダーの映像をブラウザで単独または一覧表示します。

DVRIP カメラをブラウザで WebRTC 再生する。小さな Go のバイナリが一つ。
ffmpeg も GStreamer もトランスコードも無い。レコーダーの H.264 を
そのままブラウザへ渡し、遅延は 1 秒未満。

> RTSP カメラは [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC)。
> HLS、MSE、REST API と他のプロトコルは
> [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb)。

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **すぐ映る。** 常時接続のカメラは直前の GOP を持っているので、新しい
  視聴者は一瞬で絵を受け取る。
- **H.264** と **G.711 A-law** をトランスコードせずに通す。レコーダーとの
  セッションは TCP の DVRIP。
- **インターネットへはポート一つ。** `webrtc_port` がメディアを一つの
  UDP と TCP に載せる。厳しい網には TURN。
- **グリッド、埋め込み、携帯。** 全カメラを 1 ページに、iframe 用の
  素のプレーヤー、電話でも使える配置。
- **小さい。** UI を中に入れた静的バイナリ一つ。cgo も ffmpeg も無い。

| ガイド | 構成 | API |
|---|---|---|
| [導入、ネットワーク、UI、埋め込み、切り分け](doc/guide.md) | [データの流れ、寿命、タイムアウト](doc/architecture.md) | [シグナリングの例](doc/api.md) |

## はじめに

Go 1.26 以降（公式のツールチェーン。gccgo は不可）。

```bash
git clone https://github.com/deepch/DVRIPtoWebRTC
cd DVRIPtoWebRTC
# config.json にレコーダーの URL を書く
go run .
```

<http://127.0.0.1:8083> を開く。UI はバイナリに入っているので、ビルドした
プログラムはどのディレクトリからでも動く。

```bash
CGO_ENABLED=0 go build -o dvriptowebrtc .
./dvriptowebrtc -config /etc/dvriptowebrtc.json
```

Docker:

```bash
docker build -t dvriptowebrtc .
docker run --network host -v $PWD/config.json:/app/config.json dvriptowebrtc
```

WebRTC のメディアは実行時に選んだ UDP ポートを使う。Docker では
`--network host` にするか、`webrtc_port` で視聴者を一つのポートにまとめ、
そのポートを公開し（`-p 8443:8443/udp -p 8443:8443/tcp`）、ホストの IP を
`ice_candidates` に書く。

## 動き

```mermaid
flowchart LR
    cam["レコーダー"] -- "DVRIP" --> hub["stream.Hub<br/>カメラごとに一つのセッション"]
    hub --> gop[("GOP キャッシュ")]
    gop --> p1["WebRTC ピア"] -- "SRTP" --> b1["ブラウザ"]
    gop --> p2["WebRTC ピア"] -- "SRTP" --> b2["ブラウザ"]
```

1. プレーヤーは `GET /stream/codec/{name}` でトラックを尋ねる。オンデマンド
   のストリームはここで接続し、コーデックを待つ（H.264 なら SPS と PPS が
   分かるまで）。
2. ブラウザは SDP offer を `POST /stream/receiver/{name}` に送る。サーバが
   答え、ピアが繋がってから視聴者を購読し、パケットを WebRTC にコピーする。
3. 常時接続の視聴者は最新のキーフレームから始まる（ストリームが直前の GOP
   を持つ）ので、絵はすぐ出る。オンデマンドは次のキーフレームから。遅れた
   視聴者はパケットを捨て、次のキーフレームで再開する。壊れた絵は出さず、
   他の視聴者を遅くしない。
4. ブラウザが離れるとピアを閉じ、視聴者を外す。オンデマンドは 20 秒誰も
   見ていなければレコーダーから切る。常時接続は切れてもつなぎ直す。

手順、寿命、ネットワークは
[doc/architecture.md](doc/architecture.md)。

コードは四つのパッケージ:

| パッケージ | 役割 |
|---|---|
| `internal/config` | `config.json` の読み取り、既定値、検証 |
| `internal/dvrip` | vdk `format/dvrip` を relay のソースに合わせる |
| vdk `av/relay` | カメラごとに一つのセッション、再接続、分配（vdk `av/pubsub`） |
| `internal/server` | ページ、シグナリング、CORS、パケット → vdk `webrtcv4` |

`main.go` がこれらを繋ぎ、フラグと停止を扱う。relay の標準ダイヤラは
RTSP だけを話すので、DVRIP クライアントは `relay.Options.Dial` で付ける。
セッションの形は hub と同じで、購読、パケットのチャネル、`webrtcv4` への
書き込み。

## 設定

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

| キー | 意味 |
|---|---|
| `http_port` | 待ち受けアドレス。`:8083` または `127.0.0.1:8083` |
| `ice_servers` | STUN/TURN の URL。サーバ**と**プレーヤーが使うので、TURN はここだけでよい |
| `ice_username`, `ice_credential` | TURN の資格情報 |
| `ice_candidates` | 告知する公開 IP（Docker ブリッジ、クラウド VM、1:1 NAT） |
| `webrtc_port` | 全視聴者で一つのポート、UDP と TCP（UDP が塞がれた網向けの ICE-TCP）。ルータや Docker で公開するポート。範囲とは同時に設定しない |
| `webrtc_port_min`, `webrtc_port_max` | メディアの UDP 範囲。両方か、どちらも無しか。min < max |
| `cross_origin_domains` | CORS で許すオリジン。空なら任意のオリジンで、資格情報は無し |
| `url` | `dvrip://` の URL。パスワードの記号はパーセントエンコード（`@` → `%40`）。[ガイド](doc/guide.md#camera-urls) |
| `on_demand` | 誰かが見ている間だけレコーダーへ繋ぐ |
| `disable_audio` | 音声トラックを作らない |
| `max_viewers` | 同時に見るブラウザ数。0 は無制限。超えると 429 |
| `udp` | 受け取るが無視する。vdk の DVRIP クライアントは常に TCP |
| `insecure_tls` | 受け取るが無視する。DVRIP に TLS は無い |
| `debug` | クライアントへ渡す。この版のクライアントはプロトコルの追跡を出さない |

未知のキーは起動時に知らせる。設定ファイルが無いときはフラグで起動する:
`-listen :8083 -udp_min 50000 -udp_max 50100 -ice_server stun:...`。
ファイルは `-config path`。

## HTTP API

| リクエスト | 応答 |
|---|---|
| `GET /` | 最初のストリームのプレーヤーへリダイレクト |
| `GET /stream/player/{name}` | プレーヤーのページ。`?embed=1` は `<iframe>` 用の素のプレーヤー |
| `GET /grid` | 全カメラを 1 ページに。`?streams=a,b` で選ぶ |
| `GET /stream/codec/{name}` | `[{"Type":"video"},{"Type":"audio"}]`。再生できるトラックごとに一つ |
| `POST /stream/receiver/{name}` フォーム `data` = base64 の SDP offer | base64 の SDP answer |
| `POST /stream` フォーム `url`, `sdp64` | 任意の DVRIP URL に対する `{"tracks":["video"],"sdp64":"..."}` |

状態コードとブラウザの例は [doc/api.md](doc/api.md)。

失敗は状態と本文で返る。404 は未知のストリーム、400 は壊れた offer、
415 は再生できるトラックが無い、502 はレコーダーに届かない（レコーダー側の
エラー付き）。自分のページに埋め込むときは `/stream/codec` のトラックごとに
transceiver を一つ足し、offer を `/stream/receiver` に送り、answer をセットする。
[`web/static/js/app.js`](web/static/js/app.js) がそれと同じことをする。

`POST /stream` はクライアントが送った URL へ繋ぐ。信用できない網には出さない。

## 制限

- **コーデック。** vdk の DVRIP クライアントが出すのは H.264 と G.711 A-law
  （PCMA）だけ。WebRTC のマルチプレクサは供給があれば H.265、PCMU、Opus も
  運べるが、このクライアントは出さない。AAC、MP3、MJPEG はトランスコードが
  必要で範囲外。再生できるトラックが無ければ 415。レコーダーを H.264 にする。
- **H.264 のプロファイル。** ブラウザが復号するのは 4:2:0 だけ。B フレームや
  珍しいプロファイルはカクつくか黒いまま。絵が悪いときは B フレーム無しの
  baseline か main にする。
- **トランスポート。** レコーダーへの TCP が一つ。URL がポートを書かなければ
  34567。`udp` と `insecure_tls` は設定のキーを揃えるために残り、セッションは
  変えない。
- **ネットワーク。** WebRTC にはブラウザとサーバの間の UDP 経路が要る。
  インターネット、NAT の向こう、Docker では STUN、多くの場合 TURN、または
  転送した `webrtc_port` と `ice_candidates` の公開 IP。

[doc/issues.md](doc/issues.md) は、旧プログラムから何が変わり、
[vdk](https://github.com/deepch/vdk) に何が足りないかを書く。

## 開発

```bash
go test -race -short ./...   # 単体テスト
go test -race ./...          # WebRTC のエンドツーエンドを含む
```

エンドツーエンドは本物の pion クライアントをサーバに当てる。単一の
`webrtc_port` を UDP と TCP の両方で試す。レコーダーは開かない。

## ライセンス

MIT。作者: [deepch](https://github.com/deepch)（ストリーミング）、
[vdalex25](https://github.com/vdalex25)（ウェブ）。

## ローカルで起動 · Go 1.26.0+

自分のテスト用ソースを使い、認証情報はリポジトリの外に保存します。サーバーは一度に一つだけ起動します。 共有前に自分のソースのアドレスに変更します。

```sh
git clone https://github.com/deepch/DVRIPtoWebRTC.git
cd DVRIPtoWebRTC
go run . -config config.json
```

### 設定 · [config.json](config.json)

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

下記のページを開きます。映像が出ない場合は最初のキーフレーム、コーデック対応、ファイアウォールを確認してください。

<http://127.0.0.1:8083/stream/player/camera> · [API](doc/api.md) `GET /stream/codec/camera`

キーフレーム間隔の短い H.264 を使います。WebRTC では HTTP が動作しても ICE 接続を確認してください。

### Docker Compose · Linux

イメージをローカルでビルドします。Compose の例は Linux のホストネットワークを使います。プライベートネットワークで実行します。

```sh
docker compose -f doc/compose.yaml up --build
```

コンテナ内のループバックはコンテナ自身を指します。ホスト上のソースには接続できるアドレスを設定ファイルのコピーに指定します。

ブリッジでは server に次の項目を設定し、ice_candidates に接続可能なホストのアドレスを指定します。 `webrtc_port=8443`.

```sh
docker build -t dvriptowebrtc:local .
docker run --rm -p 8083:8083 -p 8443:8443/udp -p 8443:8443/tcp -v "$PWD/config.json:/app/config.json:ro" dvriptowebrtc:local
```

### 開発

```sh
go test -short ./...
python3 .github/check_docs.py
```

関連プロジェクト · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
