# 実行の再送信

`experiment retry` は終了済みWorkflowから実行を選び、新しいWorkflowへ送信します。

送信後は新しいWorkflow名で監視します。[本実行の自動再試行](execution.md#失敗と再試行) とは別の操作です。

```sh
# 対象の確認のみ。S3への書き込みやArgoへの送信は行わない
simworkflow experiment retry --dry-run WORKFLOW_NAME

# 失敗分を再送信
simworkflow experiment retry WORKFLOW_NAME

# 指定した2件のrun IDを送信前に確認
simworkflow experiment retry --dry-run --run RUN_ID_1,RUN_ID_2 WORKFLOW_NAME

# 指定した1件だけを再送信（成功済みでも指定可）
simworkflow experiment retry --run RUN_ID_1 WORKFLOW_NAME

# 並列数・各実行のタイムアウトを変更して再送信
simworkflow experiment retry \
  --max-parallel-runs 4 --timeout 2h \
  WORKFLOW_NAME

# 停止などで未実行・未完了になった組み合わせも含める
simworkflow experiment retry --include-unfinished WORKFLOW_NAME
```

対象は `Succeeded`・`Failed`・`Error` のWorkflowです。実行中なら終了を待つか、`experiment stop` で停止して終了を確認します。

## 対象の選択と引き継ぐ設定

| 指定 | 再送信する実行 |
| --- | --- |
| 既定 | 事前計算または本実行が最終的に `Failed`・`Error` になった実行。Pod作成前のテンプレート失敗を含む |
| `--include-unfinished` | 既定の対象に未実行・スキップ・本実行に進めなかった実行を追加 |
| `--run` | 成否を問わず指定したrun IDのみ。`--include-unfinished` より優先 |

run IDは `runs.csv` などで確認し、複数ならカンマで区切ります。`--dry-run` で対象を確認してください。指定したWorkflowの計画だけを使うため、別の再送信で成功済みの実行も対象になります。

元の計画のイメージ・マップ・構成・シード・リソース・収集対象・run IDを引き継ぎます。実行ID、保存先、署名付きURLは新しくなります。既定では事前計算から、[`skipPrecompute: true`](experiment-yaml.md#事前計算を省略する) なら本実行から始めます。

並列数・タイムアウト・ServiceAccountは変更できます。ServiceAccountの記録がなければ `simworkflow` を使います。[署名付きURLの期限](execution.md#タイムアウトと署名付きurlの期限) は再送信にも適用されます。

実際の送信には、計画のハッシュとhelperのdigestを含む `reproduction.json`、digestで固定したエージェント・シミュレーター、マップのチェックサムが必要です。これらがない古い実験はYAMLから新しく送信してください。S3内の入力とクラスタからイメージを取得できる状態も維持します。

## 再送信分を含めて結果を取得する

```sh
simworkflow experiment results --with-retries ORIGINAL_WORKFLOW

simworkflow experiment download \
  --with-retries --include summary --stage simulation \
  ORIGINAL_WORKFLOW

simworkflow experiment download \
  --with-retries --file logs/simulation/rescue.log.7z --stage simulation \
  ORIGINAL_WORKFLOW
```

`--with-retries` を付けると、元の実験と、その実験から派生した再送信を対象にします。再送信先のWorkflow名を指定しても、元の実験を起点に同じ範囲を調べます。

各run IDについて、送信日時が新しい成功試行を採用します。成功試行がなければ、最も新しい試行を採用します。同じ日時なら保存先の実行IDの辞書順で決定します。成功判定はArgoの本実行の終了状態を使います。後続の試行が実行中・失敗でも、それ以前に成功した試行があればその結果を維持します。

要約・進捗・ログ・設定・事前計算データはすべて採用した同じ試行から取得します。要素が未保存でも別の試行から補完しません。`--include`・`--file`・`--run`・`--stage` の指定は通常のダウンロードと同じです。`plan.json` は元の実験全体の計画です。

`results --with-retries` は各要約に `sourceWorkflow`・`sourceExecutionId`・`attemptPhase` を追加します。`download.json` にはrun IDごとの採用試行と、各ファイルのWorkflow・実行ID・取得元のS3キーを記録します。統合結果の状態は全件成功なら `Succeeded`、未完了があれば `Incomplete`、それ以外に失敗があれば `Failed` です。元のArgo Workflowの状態は変更しません。

## ダウンロード済みファイルと履歴

統合ダウンロードの既定出力先は `artifacts/<指定したWorkflow名>-with-retries/` です。通常のダウンロード先と分けています。同じ採用試行のままであれば、同じ出力先へログなどを追加できます。

再送信によって採用試行が変わったら、以前の要約と別の試行のログが混ざらないように、新しい `--output` を指定します。

`--with-retries` なしの `results`・`download` と、`status`・`stop` は指定Workflowだけが対象です。

統合取得にはS3の一覧取得権限と、元のWorkflow・全再送信先へのArgo APIアクセスが必要です。取得を終えるまで関連WorkflowとS3の `reproduction.json`・`retries/<execution-id>.json` を残してください。

Argoへの送信後にS3の再送信一覧の保存だけが失敗した場合、コマンドは送信済みのWorkflow名とエラーを表示します。同じコマンドをすぐに再実行すると重複送信になるため、そのWorkflowの状態を確認してください。そのWorkflow名を直接指定した `download --with-retries` では、明示指定した試行も取得対象に含めます。

[再現用ZIP](reproduction.md) は指定Workflow単体を保存します。再送信分には元のYAMLを含めず、部分計画を `plan.json` に保存します。`reproduce` は独立した新規実験になります。

[ドキュメント一覧へ](README.md)
