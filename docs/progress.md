# 実験の管理・進捗・スコアの確認

`WORKFLOW_NAME` は `experiment submit` が返した名前です。分からない場合は `experiment list` で確認します。オプションはWorkflow名より前に置きます。

```sh
simworkflow experiment list
simworkflow experiment status WORKFLOW_NAME
simworkflow experiment status --watch WORKFLOW_NAME
simworkflow experiment status --watch --plain WORKFLOW_NAME
simworkflow experiment results WORKFLOW_NAME
```

## 実験を一覧表示する

```sh
simworkflow experiment list
simworkflow experiment list --phase Running
simworkflow experiment list --limit 20
simworkflow experiment list --format json
simworkflow experiment list --format text
```

指定した名前空間のSimWorkflow管理下のWorkflowを、作成日時の新しい順（同時刻は名前順）に表示します。端末では画面の高さに合わせてページ分けし、パイプやリダイレクトでは全件を出力します。

| オプション | 動作 |
| --- | --- |
| `--phase PHASE` | `Pending`・`Running`・`Succeeded`・`Failed`・`Error` のいずれかで絞る |
| `--limit N` | 絞り込み後に最新N件を表示。0は全件 |
| `--format auto` | 既定。端末上ではページ表示、それ以外では通常の表 |
| `--format text` | 端末上でもページ切り替えを使わず表を全件出力 |
| `--format json` | 名前・名前空間・状態・停止要求・作成／開始／終了日時のJSON配列 |

日時はUTCです。`--limit` は取得後の表示件数を制限します。`SHUTDOWN` が `Stop` なら、`Running` でも停止要求済みです。

| 一覧のキー | 操作 |
| --- | --- |
| ↑／↓、Enter | 実験を選んで進捗を開く |
| ←／→、PageUp／PageDown | 前後のページへ移動 |
| Home／End | 先頭・末尾へ移動 |
| `d` | [削除対象のWorkflowとS3データ](execution.md#実験と保存データを削除する) を確認 |
| `r` | 再送信するrun IDを↑／↓とSpaceで選び、Enterで確認 |
| `w` | 全実行・全段階の結果を `artifacts/WORKFLOW_NAME` にダウンロード |
| `q`／Esc | 進捗から一覧へ戻る、一覧を閉じる |

確認画面では `y` で実行、Escでキャンセルします。結果画面からはEnterで戻ります。

一覧の取得にはArgoだけを使います。Argoから参照できない実験は表示されません。[操作ごとの接続設定](configuration.md#コマンド別の接続要件) も確認してください。

## 実験を停止する

```sh
simworkflow experiment stop WORKFLOW_NAME
simworkflow experiment list --limit 20
```

指定したWorkflow全体にArgoの [Stop](https://argo-workflows.readthedocs.io/en/latest/cli/argo_stop/) を要求します。対象はSimWorkflow管理下の1件で、名前を完全指定します。停止には [`workflows` の `patch` 権限](connections.md#argoの403) が必要です。

停止すると実行中の処理を中断し、待機中の通常ステップも開始しません。再開はできません。コマンドは要求の受付時点で戻るので、`list` で終了を確認します。通常は `Failed` になり、`status --watch` も非成功で終了する場合があります。

中断した段階の要約やログは保存されない場合があります。S3に保存済みの結果は [ダウンロード](download.md) できます。

## 組み合わせごとのスコアを比較する

[grouped-modules.yaml](../examples/experiments/grouped-modules.yaml) を自分の環境に合わせて送信した例です。グループ `B` の選択をそろえ、`A` の `astar` を基準に `dstar` との差を調べます。

```sh
simworkflow experiment compare --group A --baseline astar WORKFLOW_NAME
simworkflow experiment compare --group A --baseline astar --with-retries --format csv WORKFLOW_NAME > comparison.csv
```

同じエージェント・マップ・バージョン・シードで、比較対象以外のモジュール、DevelopData、リソースなども等しい実行を1行にまとめます。`--group` には `matrix.groups` の名前を指定します。必要なら `--agent` で対象のエージェントを絞れます。

`score.<候補>` は成功した本実行のスコア、`delta.<候補>` は基準候補を引いた差です。`--baseline` を省略すると、各エージェントで保存済み計画に最初に現れる候補を基準にします。スコアがなければ空欄になり、失敗・未計画・未取得などの内訳を `missing_reasons` に記録します。基準のスコアが欠けている行では差も空欄になります。CSVの `sources` 列には候補ごとのrun IDと取得元WorkflowがJSONで入ります。

`--with-retries` で元の実験と再送信を合わせて比較します。再送信先のWorkflow名を指定する場合もこのオプションを付けます。

## 失敗分の再送信と結果の統合

```sh
simworkflow experiment retry --dry-run WORKFLOW_NAME
simworkflow experiment retry WORKFLOW_NAME
simworkflow experiment results --with-retries WORKFLOW_NAME
```

`retry` は既定で失敗分を再送信します。成功済みの実行を選ぶには `--run` を使います。試行の選び方は [再送信と結果の統合](retry.md) を参照してください。

## TUIの操作

| 操作 | キー・入力 |
| --- | --- |
| 実行を選択 | ↑／↓、j／k、行のクリック |
| ページ移動 | PageUp／PageDown、Home／End |
| スクロール | マウスホイール、←／→、h／l |
| 設定詳細を開く | Enter |
| 詳細から一覧へ戻る | Esc、Backspace |
| SimScopeで開く（任意） | 詳細画面でw |
| 監視を終了 | q、Ctrl+C（一覧ではEscも利用可能） |

監視を閉じても実験は続きます。完了後もTUIで結果を確認できます。

## 選択した実行の設定詳細

Enterで送信時の `plan.json` を表示します。失敗時は画面上部に該当する段階、Argoのメッセージ（`OOMKilled` など）、保存済み要約のエラーが表示されます。

- 実験・構成ID、マップの確定したバージョン・取得元・SHA-256、シード
- イメージ、シミュレーションのステップ数、種類別に適用するCPU・メモリ
- 選択したグループ名と候補名（`A=astar` など）、展開済みのモジュール構成、並列数、タイムアウト、収集対象
- DevelopDataの固定値・選択候補を統合した上書き値（JSON表記）。イメージ内の未指定の既定値は含みません。

詳細を開いている間も進捗は更新されます。

詳細画面の `w` でSimScopeを開けます。実行中はリアルタイム接続、終了後は保存ログを再生します。SimScopeは任意機能です。接続先を設定していない場合は設定方法を案内します。[SimScope連携](simscope.md) に接続条件をまとめています。

## 進捗の見方

`status` は1回、`status --watch` は約5秒ごとに、実行ごとの段階・状態・完了ステップ数／総ステップ数・最新スコア・進捗の更新経過時間を表示します。完了ステップ数はカーネルログから読み、経過時間からは推定しません。

`ELAPSED` は現在の `STAGE` のPod開始からの経過時間です。初期化を含み、再試行でリセットされます。終了後は所要時間、未開始・日時不明の場合は `-` です。

`MEM SERVER`・`MEM FIRE`・`MEM POLICE`・`MEM AMB` は、表示中の段階のサーバー・消防・警察・救急コンテナのメモリ使用量です。対応する署・センターも各エージェントの値に含みます。単位はMiB/GiBです。TUIでは横方向にスクロールするか、実行を選択してEnterを押すと確認できます。詳細画面では使用量・コンテナの上限・ピーク値と最終計測からの時間を表示し、画面を開いたまま更新します。通常の `status` と `--watch --plain` にもメモリ列を表示します。

| メモリの表示 | 意味 |
| --- | --- |
| `1.25GiB` | 最近の計測値 |
| `1.25GiB~` | 計測から20秒以上経過。リアルタイム値としては古い値 |
| `1.25GiB*` | コンテナまたは段階が終了した後の最終取得値 |
| `-` | 未取得、未対応のワーカー、または計測不能 |

対応helperは約5秒ごとに計測し、S3経由で通知します。追加のKubernetes権限は不要です。

使用量には子プロセスとファイルキャッシュも含みます。最大使用量は詳細のピーク（カーネルの記録、なければ計測値の最大）で確認します。`experiment download --include progress` で取得できるのは最終進捗の計測値です。

`Workflow Elapsed` は待機を含む実験全体の経過時間です。TUIでは毎秒、テキスト表示では状態取得時に更新します。

| 表示 | 意味・確認すること |
| --- | --- |
| `precompute` | 事前計算中。本実行はこの段階の成功後に開始 |
| `simulation` | 本実行の段階 |
| ステップ数が `-` | 起動待ち・初期化中、または進捗に未対応の旧ワーカー |
| `unavailable` | 進捗の取得エラー。実験そのものの失敗とは区別する |
| 更新経過時間が増える | Podの状態や通信を確認。表示は最後に保存された進捗 |

ワーカーは各段階の `progress.json` を約5秒ごとにS3へ保存します。進捗保存の失敗は実験の成否に影響しません。通信エラー時は直前の表示を維持し、完了後も復旧まで再取得します。`unavailable` が続く場合は [トラブル対応](connections.md#実行や結果取得で困ったとき) を参照してください。

## シミュレーション終了後の処理

一覧の `ACTIVITY` 列で、結果収集コンテナ `main` の処理を確認できます。TUI・`--plain`・通常のstatusで共通です。

| ACTIVITY | 処理 |
| --- | --- |
| Reading score | ログ末尾から最終スコアを取得 |
| Compressing | 結果または事前計算データを圧縮 |
| Uploading precompute | 事前計算データをS3へ保存 |
| Uploading results | 結果バンドルをS3へ保存 |
| Uploading summary | 要約をS3へ保存 |
| - | 実行中、完了、または未対応helper |

結果保存が終わるまで `Running` が続きます。画面の更新間隔より短い処理は `main` の標準出力で確認できます。

表示には対応済みhelperイメージが必要です。CLIだけを更新しても、送信済み実験には反映されません。結果収集のCPU・メモリは [実験YAML](experiment-yaml.md#実行の制限と結果収集リソース) で指定できます。

## STATEの件数と推定時間

`status --watch` は画面上部に、実行一覧全体のSTATE別件数と推定時間を固定表示します。画面外の行も集計に含めます。狭い端末では折り返して表示し、その下の実行一覧をスクロールできます。`--plain` や通常の `status` にも同じ集計を表示します。

```text
STATE (total 100): Pending:70 Running:10 Succeeded:18 Failed:2 Error:0 Not run:0
Estimate: remaining ~34m0s | total ~52m0s | samples:28 parallel:10
```

- `STATE` は現在の段階ごとの件数です。事前計算の `Succeeded` も含み、その後の本実行は残り時間に算入します。
- `remaining` は残り時間、`total` は開始から完了までの推定時間です。`samples` は速度計算に使った実行数、`parallel` は同時実行数です。
- ステップ速度と事前計算時間から推定します。サンプル不足や通信停止時は推定を保留し、結果保存中は `finishing and saving results`、終了後は `finished` と表示します。

待ち時間・転送・再試行などで推定値は変動します。制限時間は `spec.execution.timeout` で指定します。

TUIの経過時間と推定残り時間は毎秒更新し、新しい進捗データは約5秒ごとに取得します。

## テキストで監視する

```sh
simworkflow experiment status --watch --plain WORKFLOW_NAME
```

標準入力・標準出力が端末でない場合や `TERM=dumb` の場合もテキスト表示です。Workflowが完了し、進捗の取得エラーがなくなった時点で終了します。

## スコアと結果要約

`results` は実行ごとの要約をJSON配列で返します。各実行で本実行の要約を優先し、なければ事前計算の要約を使います。まだどちらもない実行があれば `status` で進捗を確認してください。

| 項目 | 意味 |
| --- | --- |
| `stage`・`phase` | 対象の段階とその結果。`precompute` の成功後も本実行が残る |
| `workflowPhase` | Workflow全体の状態 |
| `score` | 本実行の `kernel.log` にある最後の `Score:` または `Score=` の値。取得できない場合は省略 |

`experiment download` で要約・ログ・設定・事前計算データを選んで取得できます。構成・段階・ログ単体での絞り込みは [ダウンロード手順](download.md) を参照してください。

## 関連ガイド

- [必要な結果をダウンロードする](download.md)
- [SimScopeの設定と接続条件](simscope.md)
- [結果の保存先と失敗・再試行の扱い](execution.md)

[ドキュメント一覧へ](README.md)
