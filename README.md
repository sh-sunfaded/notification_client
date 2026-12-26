# notification_client

Discordの新着やRSSを定期的に確認し、Linuxのデスクトップ通知で知らせる常駐プログラムです。Go製の単一バイナリで、ランタイムは要りません。

| 通知元 | 通知先 |
| --- | --- |
| Discord([manybot](https://manybot-xi.vercel.app) のAPI経由) | デスクトップ通知(`notify-send`) |
| RSS(YouTubeチャンネルなど) | 任意のコマンド |
| | Webhook |

## 必要なもの

- Linux(x86_64 / arm64)
- `notify-send`(libnotify)と、mako・dunstなどの通知デーモン
- ソースからビルドする場合はGo 1.23以降

## インストール

```sh
git clone https://github.com/sh-sunfaded/notification_client
cd notification_client
go mod tidy
CGO_ENABLED=0 go build -o notification_client .
bash install.sh
```

`~/.local/opt/notification_client/` にバイナリを置き、設定ファイルのひな形とsystemdのユーザーサービスを用意します。既存の設定ファイルは上書きしません。

## 設定

`~/.config/notification_client/config.json` を編集します。使わない通知元と通知先は消してください。RSSをデスクトップに通知するだけなら、これで足ります。

```json
{
  "state_file": "~/.config/notification_client/state.json",
  "sources": [
    {
      "type": "rss",
      "name": "youtube",
      "app_name": "youtube",
      "feed_url": "https://www.youtube.com/feeds/videos.xml?channel_id=<CHANNEL_ID>",
      "poll_interval_sec": 900
    }
  ],
  "sinks": [
    { "type": "notify-send", "name": "desktop", "app_name_from_source": true }
  ]
}
```

Discordやコマンド、Webhookの書き方は [config.example.json](config.example.json) にあります。Discordを使う場合は、APIキーを保存します。

```sh
printf '%s' 'mbk_YOUR_KEY' > ~/.config/notification_client/manybot_key.secret
chmod 600 ~/.config/notification_client/manybot_key.secret
```

## 起動

```sh
~/.local/opt/notification_client/notification_client --once   # 1回だけ確認
systemctl --user enable --now notification-client             # 常駐
journalctl --user -u notification-client -f                   # ログ
```

初回は今ある項目を既読にするだけで、通知は出ません。2回目以降の新着から通知します。

APIキーが無効だと、1回通知して終了します。キーを直してからサービスを起動し直してください。

## ライセンス

[MPL-2.0](LICENSE)
