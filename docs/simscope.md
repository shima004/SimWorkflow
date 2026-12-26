# SimScopeで実行を見る（任意）

SimScopeを用意すると、本実行のリアルタイム表示と保存ログの再生ができます。CLIの進捗画面から、対象の実行を選んで開きます。

```sh
simworkflow experiment status --watch WORKFLOW_NAME
```

[進捗画面](progress.md#tuiの操作) で実行を選び、Enterで詳細を開いて `w` を押すと、既定ブラウザでSimScopeが開きます。`experiment list` の `w` はダウンロードです。

接続先は `simScope.url` または環境変数・`.env` の `SIMSCOPE_URL` で指定します。

```yaml
simScope:
  url: https://simscope.example.com
```

環境変数または `.env` で指定する場合：

```dotenv
SIMSCOPE_URL=https://simscope.example.com
```

SimScopeの [URLパラメータ](https://github.com/shima004/SimScope#url-パラメータ) に合わせ、エージェント名を `team`、マップ名とバージョンを `map` に渡します。

## 実行中：リアルタイム接続

本実行中はPod IPとポート27931を `host`・`port` に渡します。SimScopeサーバーからPodへのTCP接続が必要です。接続前の状況やPerceptionの詳細は保存ログで確認します。

事前計算中や起動待ちの場合は本実行開始後に `w` を押します。独自helperではArgoまたはS3の進捗からPod IPを取得できることを確認してください。

## 終了後：保存ログの再生

本実行がSucceeded・Failed・Errorなら、保存済みの `rescue.log.7z` のURLを `url` に渡して自動読み込みします。失敗した実行でも、その段階の要約とログが保存されていれば再生できます。

初回は `logs/simulation/rescue.log.7z` をS3の閲覧用領域に保存し、同じ結果の再生時に再利用します。`bundle.zip` は部分取得、旧 `bundle.tar.gz` は全体を取得・展開するため、一時領域を確保します。

S3の読み取り・書き込み権限が必要です。ブラウザのURLには7日間有効な署名付きURLが含まれるため、共有は避けてください。期限後は再度 `w` で開けます。

`outputs.collect` に `simulatorLogs` を含めてください。ログ・要約の転送がまだ終わっていない場合は、保存完了後に再度 `w` を押します。SimScopeサーバーがS3へ到達でき、URL読み込み用の `/fetch-proxy` が有効になっている必要があります。

## ブラウザの起動

Linuxは `xdg-open`、macOSは `open`、Windowsは `rundll32 url.dll,FileProtocolHandler` を使用します。Linuxで `xdg-open` がない場合は、`wslview`、`rundll32.exe`（WSLのWindows既定ブラウザ）、`gio open`、`sensible-browser` の順に探します。GUIセッションと既定ブラウザを設定してください。起動に失敗した場合はTUIにメッセージを表示し、一覧・詳細の操作を継続できます。`--plain` の表示ではキー操作は使用できません。

[ドキュメント一覧へ](README.md)
