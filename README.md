# notification_client

Discord通知API(manybot)をポーリングして、makoにデスクトップ通知として表示するLinux常駐デーモン。

- **NuGet依存ゼロ**(BCLのみ: `HttpClient` + `System.Text.Json` + `Process`)
- 通知の表示は `notify-send`(libnotify)に委譲、makoが最終表示
- カーソル方式(`after` / `next_after`)の差分ポーリング、状態はJSON 1ファイル
- 設定はCLIで変更可能(`config get/set/list`。型検証付き)

## インストール(配布バイナリ + install.sh)

セルフコンテナ版はSDK・ランタイム不要の単一バイナリ(約14MB)です。tar.gzを展開して中の `install.sh` を実行します:

```console
$ tar -xzf notification_client-linux-x64.tar.gz
$ ./install.sh
```

`install.sh` はこの順で資産を探します: ①スクリプトと同じ場所にある展開済みファイル ②引数に渡したtar.gz ③GitHub Releasesからのダウンロード(要repo公開 or `GITHUB_TOKEN` 環境変数)。

やってくれること: arch自動判別(x86_64/arm64、muslは拒否)、バイナリ設置(`~/.local/opt/notification_client`)、config雛形の複製、systemd user unitの設置、依存検査(notify-send不在ならディストロ別のlibnotify導入ヒント、通知デーモン検知)。**makoのconfigには触れません**(criteria例は標準出力に表示するだけ)。

オプション:

- `--prefix DIR` … 既定 `~/.local` 以外への設置
- `--no-systemd` … systemd unitの設置をスキップ(WMのautostartで起動する場合)
- `--repo OWNER/NAME` `--tag vX.Y.Z` … ダウンロード元の指定

## 必要なもの

- (配布バイナリの場合)なし。自己完結です
- (ソースからframework-dependentで動かす場合) .NET 10 ランタイム
- `notify-send`(libnotify)、通知デーモン(mako等)、`xdg-open`

## ビルド

```console
$ dotnet publish -c Release -o out
$ # publish成果物はapphost単体ではなく、ディレクトリごと設置する(apphostはdllと同DIR必須)
$ mkdir -p ~/.local/opt/notification_client
$ cp -r out/. ~/.local/opt/notification_client/
```

## 設定

```console
$ mkdir -p ~/.config/notification_client
$ cp config.example.json ~/.config/notification_client/config.json
$ # config.json の guild_id 等を編集

$ # APIキー(1行、mbk_...のASCII文字列)はファイルに保存して権限を絞る
$ echo "mbk_YOUR_KEY" > ~/.config/notification_client/manybot_key.secret
$ chmod 700 ~/.config/notification_client
$ chmod 600 ~/.config/notification_client/manybot_key.secret
```

configの主な項目(`config.example.json` 参照):

| 項目 | 既定 | 意味 |
|---|---|---|
| `base_url` | manybotのURL | APIのベース |
| `guild_id` | (必須) | キーを発行したサーバのID |
| `poll_interval_secs` | 45 | ポーリング間隔(10〜3600に丸め) |
| `ignore_bots` | true | Bot投稿を通知しない |
| `storm_threshold` | 5 | 1ポールでこの数を超えたら1通に束ねる |
| `notify_timeout_ms` | 0 | 通知の寿命(ミリ秒)。0はmako側の既定に従う(通常は消えない)。例: 10000で10秒 |
| `state_path` | `~/.local/state/...` | カーソルと履歴の保存先 |

## 設定の変更(CLI)

config.jsonを手で編集せずに、型検証付きで読み書きできます。未知のキーや型違いは拒否され、値は既知の範囲に丸められます:

```console
$ notification_client config list
$ notification_client config get poll_interval_secs
$ notification_client config set poll_interval_secs 60
$ notification_client config set ignore_bots false
$ notification_client config set notify_timeout_ms 10000
```

`--config PATH` はconfigサブコマンドにも使えます(任意のファイルを対象に):

```console
$ notification_client --config ~/.config/notification_client/config.json config list
$ notification_client config --config ~/.config/notification_client/config.json list
```

保存はtmp+renameの原子書き込みです。daemonは次のポールで変更を拾います(再起動不要)。

## 動作確認

```console
$ NOTIFICATION_CLIENT_API_KEY=mbk_... notification_client --dry-run --once
[notify] #zatsudan | carol: 明日の集会は10時です
$ notification_client --history 20   # 受け取った通知の履歴を見る
```

- `--once` … 1回だけポーリングして終了
- `--dry-run` … notify-sendを呼ばず標準出力に表示
- `--history [N]` … 履歴を表示して終了
- `--config PATH` … 設定ファイルの位置を指定

初回起動時は**ベースライン**(既存の通知を取り込むだけ、通知は出さない)。2回目以降に届いた新着だけを通知します。

## systemd user service

```console
$ cp notification-client.service ~/.config/systemd/user/
$ systemctl --user daemon-reload
$ systemctl --user enable --now notification-client
$ journalctl --user -u notification-client -f
```

ユニットは `LoadCredential` でキーファイルを渡し、`DOTNET_ROOT` を ~/.dotnet に設定済み。`notify-send` / `xdg-open` にはPATHが通っている必要があります(NixOSなら `Environment=PATH=/run/current-system/sw/bin` 等)。

## 配布ビルド(セルフコンテナ)

SDK・ランタイムが無いマシン向けの**単一バイナリ**(トリム+圧縮済み、約14MB):

```console
$ dotnet publish -c Release --self-contained -r linux-x64 \
    -p:PublishSingleFile=true \
    -p:PublishTrimmed=true \
    -p:IncludeNativeLibrariesForSelfExtract=true \
    -p:EnableCompressionInSingleFile=true \
    -p:DebugType=none \
    -o dist
$ install -Dm755 dist/notification_client ~/.local/bin/notification_client
```

- `v*` のタグをpushするとGitHub Actionsが linux-x64 と linux-arm64 をビルドし、Releaseに `notification_client-{rid}.tar.gz`(バイナリ・config雛形・service・install.sh・README同梱)を添付します
- JSONはソースジェネレータ(`SourceGenContext.cs`)経由にしてあり、トリムしても契約型は生きます
- **注意1**: glibc系Linux向け。Alpine等のmusl系は `-r linux-musl-x64` で別ビルド(install.shはmuslを検知して拒否します)
- **注意2**: NixOSは標準の `ld.so` 経路が無いため、foreignバイナリはnix-ldが無いと起動しません。NixOS自身へはframework-dependent側を使ってください
- `IncludeNativeLibrariesForSelfExtract` のため、初回起動時にネイティブライブラリを一時ディレクトリへ自己展開します

## mako側の設定例

```ini
[app-name="manybot-notify"]
border-color=#5865F2
default-timeout=0
```

`default-timeout=0` は通知がクリックされるまで消えない指定です。秒数で消したい場合はミリ秒で(例: 10秒なら `10000`)。daemon側で `notify_timeout_ms` を設定すれば `-t` で個別に寿命を渡せます(mako側設定より優先)。

## 仕様メモ

- ポーリングは `GET /api/v1/guilds/{guild_id}/notifications?limit=N&after={cursor}`、`Authorization: Bearer`
- カーソル(`next_after`)は原子書き込み(tmp+rename)で `state_path` に保存
- **401/403(キー不正・期限切れ)は致命扱い**: 1通通知して正常終了(exit 0)。systemdが再起動ループしないようにわざと0で止まる
- 一時的なエラーは指数バックオフ(30秒から最大10分)
- キーは環境変数 `NOTIFICATION_CLIENT_API_KEY`(値)または `NOTIFICATION_CLIENT_KEY_FILE`(ファイルパス)からのみ読む。**ログ・設定・状態ファイルに絶対に書かないこと**
- stateファイルには受信通知の本文が残るので、必要ならディレクトリ権限を700に

## トラブルシューティング

- `The application to execute does not exist: ...dll` … apphostだけを単独で置いた状態。publish成果物(dll・deps.json・runtimeconfig.json)は必ずapphostと同じディレクトリに置く
- `You must install .NET to run this application` … apphostがランタイムを見つけられない。`DOTNET_ROOT`をSDKのある場所(ユニットでは`%h/.dotnet`)に設定する
- `Request headers must contain only ASCII characters` … キーファイルに本物のキー(`mbk_`で始まるASCII文字列)が入っていない
- 通知が出ない・`notify-send failed: ... No such file or directory` … libnotify未導入。`install.sh` がディストロ別の導入コマンドを表示します
