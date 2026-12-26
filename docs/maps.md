# マップの登録と利用

マップは `map/` と `config/` をまとめ、S3のカタログへ名前・バージョンを付けて登録します。変更時には新しいバージョンを作ります。シミュレーターのイメージへマップを組み込む必要はありません。

## 登録する

マップはS3に保存します。`map` コマンドの起動には [Argo・S3・レジストリの設定](configuration.md#コマンド別の接続要件) が必要です。利用するRCRSマップを用意します。ディレクトリ、またはルートに `map/` と `config/` があるZIPを登録できます。

```text
my-map/
  map/
    map.gml
    scenario.xml
  config/
    kernel.cfg
    common.cfg
    その他の設定ファイル
```

```sh
simworkflow map register \
  --name kobe --version v1 --path ./my-map \
  --description '比較実験用の神戸マップ' --origin '配布元のURL・生成条件など'

# ZIPのルートにmap/とconfig/がある既存ZIPも登録可能
simworkflow map register \
  --name kobe --version v2 --path ./kobe-v2.zip
```

ディレクトリの場合、`map/` と `config/` だけをZIPへ収録します。これらの中にはシミュレーターへ渡すファイルだけを置いてください。同じファイル内容からは同じZIPを生成します。ZIP入力は元のバイト列を保存します。

登録時に必須ファイル、XML構文、エージェント数、危険なパスを検査し、ZIPのSHA-256・サイズ・種類別個体数・登録日時・説明を記録します。シミュレーターとの完全な互換性は実行して確認してください。ZIPと展開結果の上限はそれぞれ2GiB、最大10,000エントリです。

名前は小文字英数字とハイフンの1～63文字、バージョンは小文字英数字・ドット・アンダースコア・ハイフンの1～63文字で、いずれも先頭・末尾は英数字です。`latest` は参照用の予約語です。

## 一覧と登録内容を確認する

```sh
# 端末では名前を選ぶ画面を開く
simworkflow map list
# スクリプトなどではテキスト・JSONを選択
simworkflow map list --format text
simworkflow map list --format json
# 指定した名前のバージョン一覧と詳細
simworkflow map list --name kobe --format text
simworkflow map inspect --name kobe --version v1
```

端末の `VERSIONS` は公開済みバージョン数です。取得中は `...`、失敗時は `?` と表示します。

| 操作 | キー |
| --- | --- |
| 選択・ページ移動 | ↑／↓、PageUp／PageDown |
| 名前を部分一致で検索 | `/` |
| バージョンを表示・名前一覧へ戻る | Enter・Esc |
| バージョン一覧の横スクロール | ←／→ |
| 現在の一覧を更新 | `r` |
| 終了 | `q` |

`--format text`・`--format json` は名前だけを返します。`--name NAME` を付けると、そのマップのバージョン情報を返します。標準出力が端末でない場合も、既定は名前だけのテキスト出力です。JSONをファイルへ保存する場合、取得進捗は標準エラーへ出力されます。

登録が途中で失敗した名前が表示されても、公開済みバージョンがない場合があります。登録コマンドのエラーを確認し、同じ入力で再試行してください。

## 実験YAML

[registered-maps.yaml](../examples/experiments/registered-maps.yaml) は3つのマップバージョンを2シードずつ実行する例です。

```yaml
spec:
  simulator:
    image: ghcr.io/shima004/rcrs-server:v1.0.4
    resources:
      cpu: 2
      memory: 8Gi
    parameters:
      timesteps: 300
  conditions:
    maps:
      - name: kobe
        versions: [v1, v2]
      - name: kobe-newest
        ref: kobe
        versions: [latest]
    seeds: [1, 2]
```

`versions` に1件以上指定し、構成・シードごとに全バージョンを実行します。同じ名前とバージョンの組み合わせは、`latest` の解決後も含めて一意にします。

`name` は実験内の識別名です。カタログ名が異なる場合だけ `ref` を指定します。`latest` は登録日時が最も新しいバージョンを選び、同時刻ならバージョン名の辞書順で最後を選びます。バージョン名の数値順やSemVer順ではありません。

`validate` と `plan` はオフラインのため、登録マップのrun IDは暫定値です。`render` と `submit` がバージョン・S3参照先・SHA-256を確定し、ワーカーは実行前にハッシュを照合します。[検証済みのコピー](reproduction.md#入力を確定する時点と制限) があれば元の登録先がなくても再利用できます。

既存の直接参照も利用できます。

```yaml
maps:
  - name: existing-map
    source: s3://rescue-maps/maps/kobe.zip
    # sha256: ZIPのSHA-256（64桁の小文字16進数、省略可能）
```

`source` と `versions` は同時指定できません。直接参照で再現性が必要な場合は `sha256` も指定します。

`parameters.timesteps`（1～2,147,483,647）は両段階の `kernel.timesteps` を上書きします。省略時はマップの設定を使います。変更時の再登録は不要です。

## 保存と同時登録の条件

```text
maps/<name>/<version>/map.zip
maps/<name>/<version>/metadata.json
```

`S3_BUCKET` の上記プレフィックスを使用します。メタデータの公開が完了したバージョンだけが一覧へ現れます。既存のバージョンは更新できません。アップロード途中で失敗した場合、同じZIPなら同じバージョンの登録を再試行できます。

同じバージョンへの並行登録の排他制御にはS3の条件付きPUT（`If-None-Match: *`）を使用します。**保存先がこの条件を並行処理でも正しく実装することが前提です。** CLI以外からの直接変更を防ぐバケット権限管理も別途必要です。

S3互換サービスによっては条件付きPUTの並行処理が正しく動かず、同じ名前・バージョンへの上書きを防げない場合があります。保存先の対応が確認できるまでは、登録処理を一元化して逐次実行してください。ハッシュ照合は実行時の改変検出であり、登録時の排他制御の代わりにはなりません。

[ドキュメント一覧へ](README.md)
