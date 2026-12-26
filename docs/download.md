# 実験結果のダウンロード

`experiment download` でS3から必要な結果を取得します。`WORKFLOW_NAME` は送信時の名前、`RUN_ID` は [進捗画面](progress.md) などで確認した `run-...` に置き換えます。AWS CLIの設定は不要です。

```sh
# 全構成の本実行の要約だけ（スコアと実行条件を含む）
simworkflow experiment download \
  --include summary --stage simulation \
  --output artifacts/vc-scores \
  WORKFLOW_NAME

# 本実行のシミュレーター・エージェントのログ
simworkflow experiment download \
  --include simulatorLogs,agentLogs --stage simulation \
  --output artifacts/vc-logs \
  WORKFLOW_NAME

# 指定した1実行のrescue.log.7zだけ
simworkflow experiment download \
  --run RUN_ID \
  --file logs/simulation/rescue.log.7z \
  --output artifacts/vc-rescue-log \
  WORKFLOW_NAME

# 全構成の事前計算データZIPだけ
simworkflow experiment download \
  --include precompute --output artifacts/vc-precompute \
  WORKFLOW_NAME
```

## ダウンロードの進捗

標準エラー出力に転送量・速度・処理済み実行数を表示します。処理数には検証やスキップも含みます。端末ではバーを更新し、リダイレクト時は約1秒ごとに出力します。

```sh
# プログレスを非表示にする
simworkflow experiment download --no-progress --include summary WORKFLOW_NAME
```

`Indexing ZIP` はZIPの目次の取得、`Extracting` はファイルの展開です。`transferred` はS3からの転送量で、ローカルでの展開量は加算しません。ZIPの部分取得では目次や先読みの分も転送量に含まれます。

## 再送信分を含める

```sh
simworkflow experiment download --with-retries --include summary --stage simulation WORKFLOW_NAME
```

[再送信を含む取得](retry.md#再送信分を含めて結果を取得する) ではrun IDごとに最新の成功試行を選び、成功がなければ最新の試行を使います。既定の出力先は `artifacts/<Workflow名>-with-retries/` です。採用試行が変わったら新しい `--output` を指定します。

## 選択できる要素

`--include` はカンマ区切りで複数指定できます。省略時は `all` です。

| 値 | 取得する内容 |
| --- | --- |
| `plan` | 実験全体の `plan.json`。構成ID・run ID・モジュール・マップ・リソースなど |
| `summary` / `score` | 段階ごとの `summary.json`。スコアは本実行の要約に含まれます |
| `progress` | 段階ごとの最終保存済み `progress.json` |
| `simulatorLogs` | カーネル・サーバー・rescue.log.7zなどのログ |
| `agentLogs` | 種類別のエージェントログ（内部ログを含む） |
| `precompute` | 実行ごとの事前計算データ `data.zip` |
| `modules` | 解決後の種類別モジュール設定 |
| `config` | マップにシード・ステップ数を反映したシミュレーター設定 |
| `bundle` | 展開前の `bundle.zip`（旧形式では `bundle.tar.gz`） |
| `all` | 上記すべて。バンドルと、そこから取り出したログ・設定を両方保存します |

`--stage precompute`、`--stage simulation`、`--stage all`（既定）で段階を選べます。`plan` は実験全体、`precompute` は段階の指定にかかわらず事前計算ZIPを取得します。[`skipPrecompute: true`](experiment-yaml.md#事前計算を省略する) で送信した実験には事前計算ZIPがありません。
`--run` は完全なrun IDをカンマ区切りで指定し、省略時は全実行です。run IDは `experiment status` または `experiment results` で確認できます。

## ファイル単体の選択

`--file` はバンドル内の相対パスを完全一致で指定し、複数回指定できます。
`--file` だけを指定した場合は、指定ファイルのみを保存します。`--include` を明示すれば、要素指定と組み合わせられます。

```sh
simworkflow experiment download \
  --run RUN_ID \
  --file logs/simulation/kernel.log \
  --file logs/simulation/agent-fire-brigade.log \
  --output artifacts/vc-selected-logs \
  WORKFLOW_NAME
```

ログの指定では、パスの `precompute` / `simulation` に対応する段階だけを探します。
`--file modules/fireBrigade/module.yaml` のように段階名が入らないパスでは、`--stage` で対象を選べます。

新しいhelperが作る `bundle.zip` は、必要なファイルを部分取得できます。`rescue.log.7z` 自体の解凍は行いません。`--include bundle` はZIP全体を取得します。旧形式の `bundle.tar.gz` や部分取得に対応しないS3では、バンドル全体を取得してから指定ファイルを取り出します。単体ファイルだけを指定した場合も、一時領域や転送容量に余裕を持たせてください。

## 出力と未取得のファイル

既定の保存先は `artifacts/<Workflow名>/` です。同じ実験の `download.json` があれば、`--include` や `--file` でログなどを追加できます。
追加取得では、`download.json` のサイズとSHA-256が一致するファイルをスキップします。手元のファイルを編集した場合や、要約・進捗を最新の内容で取り直す場合は、新しい `--output` を指定してください。

```text
<output>/
  download.json
  runs.csv                          # run IDと実験条件・取得ファイルの対応表（自動生成）
  runs.json                         # 各runの詳細な実行条件と取得元（自動生成）
  plan.json                         # 選択時
  <run-id>/
    precompute/
      summary.json                  # 選択時
      data.zip                      # 選択時
      logs/...
    simulation/
      summary.json                  # 選択時
      logs/kernel.log
      logs/rescue.log.7z
      modules/<role>/module.yaml
      scenario/config/...
```

ログのパスから `logs/<stage>/` の段階名を除き、各段階の `logs/` に配置します。ファイルとマニフェストは0600、作成するディレクトリは0700です。
`download.json` は全ファイルのS3キー・サイズ・SHA-256と、直近のWorkflow状態・選択内容・追加件数・未取得項目・スキップ・エラーを記録します。

`runs.csv` と `runs.json` は取得済みの全実行とファイルの対応表です。`--file` だけでも生成されます。

- CSVは1実行1行で、run ID、保存先、エージェント、マップとバージョン、シード、構成ID、取得元Workflow・実行ID、ファイル一覧を記録します。
- `group.<名前>` はグループの選択、`module.<キー>` は実装クラス、`developData.<キー>` はJSON形式の上書き値です。未指定は空欄です。
- JSONにはイメージ・CPU・メモリなどの詳細も含みます。

対応表も `download.json` で管理します。分析用に編集する場合は別名でコピーしてください。

実行中でも、S3へ公開済みの結果を取得できます。ログは通常、各段階の終了後にバンドルとして公開されます。
`--include all` は存在する結果を保存し、未保存の項目をマニフェストへ記録します。明示的に選んだ要素・単体ファイルが存在しない場合は、取得できたファイルとマニフェストを残して終了コード1を返します。すべて未保存の場合も終了コード1です。
通信や破損アーカイブなどのエラーでも、保存済みの完全なファイルとエラーをマニフェストに残します。転送途中のファイルは削除します。

1バンドルの展開量は16GiB、エントリ数は100,000件、結果ZIPの目次は32MiBが上限です。

イメージ・マップ・実行計画も含めて別環境で再実行する場合は、[再現用ZIP](reproduction.md) の `experiment export` を使います。

[ドキュメント一覧へ](README.md)
