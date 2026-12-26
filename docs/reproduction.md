# 実験をZIPで保存・再実行する

`experiment export` は終了した実験の入力・イメージ・参考結果を再実行用のZIPにまとめます。Dockerは不要です。結果だけなら [ダウンロード](download.md) を使います。

## 保存する

元の環境で `simworkflow experiment list` を実行し、終了済みのWorkflow名を確認します。ArgoからWorkflowを参照でき、S3とレジストリからマップ・イメージを取得できるうちに保存してください。

再送信した場合も、ZIPはWorkflowごとに作成します。元のWorkflow名なら全体の計画、再送信先の名前ならその部分計画を保存します。複数の試行から成功結果をまとめて取得するには [`download --with-retries`](retry.md#再送信分を含めて結果を取得する) を使います。

```sh
simworkflow experiment export --output experiment.zip WORKFLOW_NAME

# 保存済みのサーバー・エージェントログも含める場合
simworkflow experiment export --include-logs --output experiment-with-logs.zip WORKFLOW_NAME
```

オプションはWorkflow名より前に置きます。`--output` の省略時は `WORKFLOW_NAME.zip` です。保存先には新しいファイル名を指定します。対象は `Succeeded`・`Failed`・`Error` で終了したWorkflowです。

別の端末で再実行する場合は、作成したZIPをそのままコピーします。

| 内容 | ZIP内の場所 |
| --- | --- |
| 展開済みの実行計画（モジュール・グループ選択、マップ、シード、ステップ数、リソース、並列数、制限時間） | `plan.json` |
| 解決済みの実験YAML（送信時に保存されている場合） | `experiment.yaml` |
| シミュレーター・エージェント・helperの実際のイメージ | `images/`（OCI形式） |
| マップZIP | `maps/<sha256>.zip` |
| 取得できた段階別の要約・スコア、モジュール・サーバー設定、事前計算データ | `results/` |
| バージョン情報、入力の対応、ファイルのSHA-256、未取得の参考結果 | `manifest.json` |
| 再実行の案内 | `README.md` |

同じマップとイメージレイヤーは重複を除きます。ログは収集済みのものを `--include-logs` で追加できます。欠けた参考結果は `missingResults` に記録されますが、入力マップとイメージは必須です。

`bundle.zip` では必要な結果だけを部分取得します。旧形式の `bundle.tar.gz` にも対応します。

CLIの接続設定・認証情報、署名付きURLを含むワーカー設定、元のWorkflowは保存しません。イメージの内容と、選択したログ・結果はそのまま保存します。共有前に機密情報や再配布できないファイルが含まれていないか確認してください。

## 再実行する試行を確認する

```sh
simworkflow experiment reproduce --bundle experiment.zip --dry-run
simworkflow experiment reproduce --bundle experiment.zip --dry-run --format=json
```

`--dry-run` は接続設定や `--name` なしでZIPを検証し、元の実行計画を表示します。イメージ参照を含む全項目は `--format=json` で確認できます。

表には役割別のCPU・メモリ、Podごとの最低要求、任意の1 Podを配置するためのノードのAllocatableが表示されます。CPU・メモリごとに通常コンテナの合計とinitコンテナの要求の大きい方を使います。Argoなどの追加分、空き容量、並列数は別途考慮してください。

## 別環境で再実行する

復元先にも、Argo・S3・レジストリ・実行用ServiceAccountが必要です。[実行環境の準備](distribution.md) を済ませ、復元先の接続先と認証情報を [接続設定](configuration.md) に設定します。クラスタから復元先レジストリのイメージを取得できるようにしてください。

```sh
simworkflow experiment reproduce \
  --bundle experiment.zip \
  --name reproduced-experiment
```

ZIPの整合性を検査し、イメージを `REGISTRY_URL` 配下の `simworkflow/reproduced`、マップを現在のS3バケットに登録してからArgoへ送信します。失敗時は登録済みの入力が残る場合があります。

GHCRなど所有者の指定が必要なレジストリでは、登録先リポジトリを指定します。

```sh
simworkflow experiment reproduce \
  --bundle experiment.zip \
  --name reproduced-experiment \
  --image-repository my-account/reproduced \
  --service-account simworkflow
```

送信後は、表示されたWorkflow名を `NEW_WORKFLOW_NAME` に指定します。

```sh
simworkflow experiment status --watch NEW_WORKFLOW_NAME
simworkflow experiment results NEW_WORKFLOW_NAME
```

元のサービスへの接続は不要です。新旧run IDの対応は復元先の `reproduction.json` に残ります。ZIP内の事前計算データは調査用です。[事前計算を省略](experiment-yaml.md#事前計算を省略する) した計画以外は事前計算からやり直します。

## 入力を確定する時点と制限

- `submit`・`render` は `linux/amd64` イメージをdigestで固定します。設定したレジストリ以外には匿名で接続します。
- `Verify and snapshot maps` ではS3にマップを保存します。同じSHA-256のコピーはZIP・XMLとハッシュを検査して再利用します。進捗件数は重複を除いた数です。
- SHA-256のないS3直接参照は毎回取得します。確定したrun IDはS3の `plan.json` で確認してください。
- 旧実験も元のdigestとマップのハッシュが記録され、入力を取得できれば保存できます。元のYAMLがなければ展開済み計画を使います。

対応プラットフォームは `linux/amd64` です。同じ入力でも、CPU・実行時間制限・並行処理などの違いでスコアが変わることがあります。

数GBのZIPに加え、保存・復元時の作業領域を確保してください。上限は全体1TiB、10万ファイル、1ファイル16GiB、1マップ2GiB、マニフェストと計画JSONは各32MiBです。UnixではZIPを0600、一時ディレクトリを0700で作成します。

[ドキュメント一覧へ](README.md)
