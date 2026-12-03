# notification_client

Discord通知API(manybot)をポーリングして、makoにデスクトップ通知として表示するLinux常駐デーモン。

- **NuGet依存ゼロ**(BCLのみ: `HttpClient` + `System.Text.Json` + `Process`)
- 通知の表示は `notify-send`(libnotify)に委譲、makoが最終表示
- カーソル方式(`after` / `next_after`)の差分ポーリング、状態はJSON 1ファイル

## 必要なもの

- .NET 10 ランタイム(framework-dependent で動作)
- `notify-send`(libnotify)、`xdg-open`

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
| `poll_interval_secs` | 45 | ポーリング間隔(推奨30〜60) |
| `ignore_bots` | true | Bot投稿を通知しない |
| `storm_threshold` | 5 | 1ポールでこの数を超えたら1通に束ねる |
| `state_path` | `~/.local/state/...` | カーソルと履歴の保存先 |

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

- `v*` のタグをpushするとGitHub Actionsが linux-x64 と linux-arm64 をビルドし、Releaseに `notification_client-{rid}.tar.gz` を添付します
- JSONはソースジェネレータ(`SourceGenContext.cs`)経由にしてあり、トリムしても契約型は生きます
- **注意1**: glibc系Linux向け。Alpine等のmusl系は `-r linux-musl-x64` で別ビルド
- **注意2**: NixOSは標準の `ld.so` 経路が無いため、foreignバイナリはnix-ldが無いと起動しません。NixOS自身へはframework-dependent側を使ってください
- `IncludeNativeLibrariesForSelfExtract` のため、初回起動時にネイティブライブラリを一時ディレクトリへ自己展開します

## mako側の設定例

```ini
[app-name="manybot-notify"]
border-color=#5865F2
default-timeout=10000
```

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
