# 実験の実行と結果保存

1実行は1構成 × 1マップバージョン × 1シードです。既定では事前計算と本実行を順に行います。[本実行のみ](experiment-yaml.md#事前計算を省略する) も選べます。初回は [クイックスタート](quickstart.md) を参照してください。

## 実行の順序

```mermaid
flowchart LR
    P[事前計算Pod] --> D[(S3: 事前計算データ)]
    D --> S[本実行Pod]
    P --> PL[(S3: 事前計算のログ・要約)]
    S --> R[(S3: 本実行の結果)]
```

事前計算ではマップにシードとモジュール設定を反映し、消防・警察・救急のうち存在する種類から1体ずつ接続します。正常終了後、生成データをS3へ保存します。

本実行では実行ID・run ID・マップのハッシュ・期限を照合して事前計算データを読み込み、全個体と署・センターを接続します。各段階は要約と指定ログの保存まで含みます。

事前計算に失敗した実行は本実行に進みません。他の実行は継続し、最終的に1件でも失敗するとWorkflowは失敗になります。成功分の結果は取得できます。

## コンテナとリソース

各段階は別の `linux/amd64` Podで動きます。署・センターは対応する種類の全個体とコンテナを共有します。

| 対象 | 実験YAMLの設定 | 省略時 |
| --- | --- | --- |
| シミュレーター | `spec.simulator.resources` | CPU・メモリとも必須 |
| シミュレーターの最大ヒープ | `spec.simulator.java.maxHeapPercentage` | イメージの設定を維持（[配分方法](simulator.md#サーバーの最大ヒープ)） |
| エージェントの各種類 | `spec.agents[].resources` | CPU・メモリとも必須。3種類にそれぞれ適用 |
| 種類ごとの上書き | `spec.agents[].resourcesByRole` | そのエージェントの `resources` を使用 |
| Java エージェントの最大ヒープ | `spec.agents[].java.maxHeapPercentage` | イメージの設定を維持（[OOM に関する注意](experiment-yaml.md#java-エージェントの最大ヒープ)） |
| 結果収集 | `spec.execution.collectorResources` | 1 CPU・256Mi |

1 Podの要求量はシミュレーター、エージェント3種類、結果収集、Argo executorなどの合計です。`maxParallelRuns` は同時実行Pod数の上限です。

準備用のinitコンテナには0.1 CPU・256Miを指定します。CPU・メモリの設定方法と計算例は [実験YAML](experiment-yaml.md#cpuメモリ) を参照してください。

## 送信と結果の確認

```sh
simworkflow experiment validate -f experiment.yaml
simworkflow experiment plan -f experiment.yaml
simworkflow experiment submit -f experiment.yaml --service-account simworkflow

# 送信時に表示された名前へ置き換える
simworkflow experiment status --watch WORKFLOW_NAME
simworkflow experiment results WORKFLOW_NAME
simworkflow experiment download --include summary --stage simulation WORKFLOW_NAME
```

実行用ServiceAccountは管理者が用意したものを指定します。進捗・スコアの読み方は [実験の管理・進捗](progress.md)、必要なログの取得は [ダウンロード](download.md) を参照してください。

## 送信準備の進捗

`submit`・`render` はマップの解決・検査、イメージのdigest固定、入力と設定の保存を行います。レジストリの読み取りとS3の読み書きが必要です。

準備の進捗は標準エラー出力に表示します。`Resolve map catalog` は登録マップの解決、`Verify and snapshot maps` はマップの検査と保存、`Submit workflow to Argo` はArgoへの送信です。容量が分かる転送には割合を表示します。並列処理中のバーは、現在表示している転送の進捗です。

マップは最大8件並列で検査し、[同じ内容の保存済みデータ](reproduction.md#入力を確定する時点と制限) を再利用します。

送信結果が不明なままコマンドが終了した場合は、`experiment list` でWorkflowの有無を確認してから再実行してください。同じYAMLの `submit` は、その都度新しい実験を作ります。

## 生成YAMLの確認

```sh
mkdir -p artifacts
simworkflow experiment render -f experiment.yaml --output artifacts/workflow.yaml
```

`render` はArgoへの送信を省き、Workflowをファイルに出力します。S3への書き込みを避けたい場合は `plan` を使います。

出力先には新しいファイル名を指定します。期限付きの署名付きURLを含み、有効期限内は対象オブジェクトへアクセスできるため、Gitへの登録・共有は避けてください。PodにはS3の長期アクセスキーやArgoトークンを渡さず、段階ごとに必要なURLを渡します。

## 結果の保存

結果は設定したS3バケットに保存します。ローカルへ取得するには `experiment download` を使います。`outputs.collect` で、必要なスコアとログを送信前に選んでください。

```text
experiments/<execution-id>/
  plan.json                         # 送信時に確定した実行計画
  reproduction.json                 # 入力の固定情報
  <run-id>/
    precompute/
      progress.json
      data.zip                      # 本実行へ渡す事前計算データ
      summary.json
      bundle.zip                    # 事前計算の結果一式
    progress.json
    summary.json                    # 本実行の要約・スコア
    bundle.zip                      # 本実行の結果一式
reproduction/maps/<sha256>.zip       # 再現用マップ
```

事前計算を省略した場合、`precompute/` の成果物はありません。各段階のバンドルには要約、事前計算データ（ある場合）、解決後のモジュール設定、シード・ステップ数を反映したサーバー設定、状態ファイルを保存します。ログは `outputs.collect` で指定した対象を含めます。旧helperの結果は `bundle.tar.gz` です。CLIは両形式を読み取れます。ZIPでは必要なファイルだけを部分取得できます。

ワーカー開始後の失敗やタイムアウトでも結果保存を試みます。イメージ取得・準備処理の失敗、Podの強制削除、S3への通信失敗などでは要約やログを保存できない場合があります。この場合はArgoの状態とPodの終了理由を確認してください。

## 実験と保存データを削除する

[使用量](connections.md#s3-の使用量を確認する) を確認し、必要な [結果](download.md) や [再現用ZIP](reproduction.md) を先に保存します。

```sh
simworkflow experiment list
simworkflow experiment delete WORKFLOW_NAME
```

対象を確認し、削除する場合だけ次を実行します。

```sh
simworkflow experiment delete --yes WORKFLOW_NAME
```

`--yes` は `experiments/<実行ID>/` 以下を削除し、続いてArgoのアーカイブとWorkflowを削除します。途中で失敗したら同じ名前で再実行できます。

- 完了済みの実験を1件ずつ削除します。再送信分は結果を統合取得し、末端のWorkflowから削除します。
- 登録・共有マップ、イメージ、ローカルファイル、S3の過去バージョンは残ります。
- 必要な権限はArgoの `workflows` の `delete`、S3の `s3:ListBucket`、再送信インデックスの `s3:GetObject`、対象の `s3:DeleteObject` です。

## 完了Podの自動削除

成否にかかわらず、完了Podは削除待ちになってから10分後に削除されます。S3に保存されなかったログや終了理由はその前に確認してください。

Workflow自体の `ttlStrategy` はクラスタの設定に従います。結果取得や再送信にはArgo APIからWorkflowを参照できる必要があります。

## タイムアウトと署名付きURLの期限

`spec.execution.timeout` は最初のPod（事前計算を省略すると本実行）の準備開始から本実行完了までの合計時間です。S3転送とステップ間の待機も含み、本実行の開始・再試行でリセットしません。結果保存の猶予として各Podには180秒を加えた上限を設定します。

署名付きURLは発行時から7日間有効です。送信時は次の見積もりを167時間以下に制限し、期限まで1時間の余裕を残します。

```text
ceil(総実行数 / maxParallelRuns) × (timeout + 6分)
```

上限を超えた場合は、実験を分割する、タイムアウトを見直す、クラスタの容量に合わせて並列数を増やす、といった調整を行います。並列数を増やしても、Podを配置できなければ実際の待ち時間は減りません。

キュー待ちでURLの期限を超えた場合や、一時認証情報が先に失効した場合は、新しいURLを発行するために再送信が必要です。

## 失敗と再試行

本実行が `Failed` または `Error` になると、本実行だけを最大1回自動再試行します。事前計算データがあれば再利用し、要約とバンドルは同じ保存先を更新します。制限時間とURLの期限は共通です。

終了後に別のWorkflowでやり直すには [`experiment retry`](retry.md) を使います。

## ワーカー設定とWorkflowサイズ

`--config-storage` は通常 `auto` のまま使います。

| 指定 | 動作・用途 |
| --- | --- |
| `auto`（既定） | `s3-sequence` → `s3-bundle` → `s3` の順に対応形式を選ぶ |
| `s3-sequence` | 段階別の設定ZIPを使い、同じイメージ・リソースの実行を連番展開する。多数の実行でも定義サイズを抑えられる |
| `s3-bundle` | 段階別の設定ZIPを使い、各実行をrun IDで指定する |
| `s3` | 実行・段階ごとに個別の設定JSONを保存する。バンドル非対応helper向け |
| `inline` | 設定JSONをWorkflowに埋め込む。S3から設定取得できない旧helper向け |

`s3-bundle` にはhelperの `io.simworkflow.config-bundle=v1`、`s3-sequence` にはさらに `io.simworkflow.config-sequence=v1` の対応が必要です。既定のhelperを使うか、[独自helper](distribution.md#独自helperをビルドする) を更新してください。

設定バンドルは段階ごとに分かれ、各Podは自分の段階のZIP全体を取得します。設定オブジェクトを途中で変更・削除すると、後続Podや再試行が起動できなくなります。設定には署名付きURLを含むため、S3バケットは非公開で管理します。通常のダウンロードや再現用ZIPにはワーカー設定を含めず、自動削除もしません。

実行件数の固定上限はありませんが、次の容量制限があります。

| 対象 | 上限 |
| --- | --- |
| 生成するWorkflow定義 | 900KiB。超過時は送信前にエラー |
| 設定バンドル | 圧縮後64MiB・展開合計256MiB |
| 1実行・1段階の設定 | 1MiB |
| 設定バンドル内のマニフェスト | 4MiB |

イメージやリソースの異なる組み合わせが多いと、定義も大きくなります。制限を超えた場合は実験を分割してください。定義が小さくてもArgoのノード状態は実行数に応じて増えるため、大規模実験の前に管理者が [ノード状態の退避](distribution.md#大規模な実験のための設定) を設定します。

[ドキュメント一覧へ](README.md)
