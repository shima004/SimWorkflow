# SimWorkflow

SimWorkflowは、RoboCup Rescue Simulationの比較実験をYAMLで定義し、Argo Workflowsで実行するCLIです。

## 基本的な使い方

### 1. 初回の接続設定

[CLIをインストール](docs/installation.md) し、Argo Workflows・S3・レジストリの [接続先](docs/configuration.md) と [認証情報](docs/credentials.md) を設定します。Kubernetesクラスタから用意する場合は [実行基盤の準備](docs/distribution.md) を参照してください。

```sh
simworkflow config check --connect
```

### 2. 実験条件を決める

[クイックスタートの設定例](docs/quickstart.md#3-実験yamlを用意する) を `experiment.yaml` に保存し、実行ノードから取得できるエージェントイメージと登録済みマップの名前・バージョンを指定します。比較したいモジュールやシードを増やすと、組み合わせごとに実行されます。

```sh
simworkflow experiment validate -f experiment.yaml
simworkflow experiment plan -f experiment.yaml
```

### 3. 送信して進捗を確認する

`plan` の `Total runs` が想定どおりなら、実験を送信します。

```sh
simworkflow experiment submit -f experiment.yaml
```

以降の `WORKFLOW_NAME` は送信時に表示された名前に置き換えます。既定では事前計算、本実行の順に進みます。

```sh
simworkflow experiment status --watch WORKFLOW_NAME
```

### 4. スコアを確認して結果を保存する

Workflowが `Succeeded` になったら、各実行の `score` を確認し、本実行の要約を `artifacts/WORKFLOW_NAME/` に保存します。失敗した実行があれば手順5へ進みます。

```sh
simworkflow experiment results WORKFLOW_NAME
simworkflow experiment download --include summary --stage simulation WORKFLOW_NAME
```

### 5. 必要な実行だけやり直す

Workflowの終了後、次のどちらかで対象を選びます。`--dry-run` で対象を確認し、問題なければ外して再送信します。

**失敗分だけ再実行する**場合は、原因を解消してから次を実行します。

```sh
simworkflow experiment retry --dry-run WORKFLOW_NAME
simworkflow experiment retry WORKFLOW_NAME
```

**特定の組み合わせを再実行する**場合は、`status` でrun IDを確認し、`--run` に指定します。成功済みの実行も選べます。複数指定する場合はカンマで区切ります。

```sh
simworkflow experiment status WORKFLOW_NAME
simworkflow experiment retry --dry-run --run RUN_ID_1,RUN_ID_2 WORKFLOW_NAME
simworkflow experiment retry --run RUN_ID_1,RUN_ID_2 WORKFLOW_NAME
```

**再実行後の結果をまとめる**には、再送信時に表示された新しいWorkflow名（`RETRY_WORKFLOW_NAME`）で進捗を確認し、完了後に元のWorkflow名で結果を取得します。

```sh
simworkflow experiment status --watch RETRY_WORKFLOW_NAME
simworkflow experiment results --with-retries WORKFLOW_NAME
simworkflow experiment download --with-retries --include summary --stage simulation WORKFLOW_NAME
```

[`--with-retries`](docs/retry.md#再送信分を含めて結果を取得する) はrun IDごとに最新の成功結果を選びます。成功した試行がなければ最新の試行を使います。

### 6. 再現用ZIPを保存して別の環境で実行する

終了済みのWorkflowを指定すると、`export` が実行計画・イメージ・マップ・取得可能な結果を手元のZIPにまとめます。保存済みのログも含める場合は、Workflow名の前に `--include-logs` を追加します。

```sh
simworkflow experiment export --output experiment.zip WORKFLOW_NAME
```

実験全体を再現するには元のWorkflow名を、手順5で再送信した分だけを再現するには再送信先のWorkflow名を指定します。

再実行する端末にZIPをコピーします。`--dry-run` なら接続設定なしで実行回数と必要なCPU・メモリを確認できます。

```sh
simworkflow experiment reproduce --bundle experiment.zip --dry-run
```

復元先の [接続設定](docs/configuration.md) に切り替え、新しい実験名を指定します。CLIがイメージとマップを復元先に登録し、Argoに送信します。

```sh
simworkflow config check --connect
simworkflow experiment reproduce --bundle experiment.zip --name reproduced-experiment
```

送信時に表示された新しいWorkflow名で、手順3・4と同様に進捗と結果を確認します。登録先リポジトリやServiceAccountの指定は [再現用ZIPの使い方](docs/reproduction.md#別環境で再実行する) を参照してください。

## 関連ガイド

| 目的 | ガイド |
| --- | --- |
| 比較実験を設計する | [エージェントをビルド・登録（Dockerが必要）](docs/agent-build.md) → [マップを登録](docs/maps.md) → [実験YAMLでモジュール・パラメーター・リソースを指定](docs/experiment-yaml.md) |
| 実行を管理する | [進捗・停止・スコア比較](docs/progress.md) → [選択した実行を再送信](docs/retry.md) → [結果を取得](docs/download.md)・[再現用ZIPを保存](docs/reproduction.md) |
| 実行基盤を運用する | [構成と権限](docs/distribution.md) → [K3sとAnsible](docs/k3s-cluster.md)（クラスタがない場合）→ [Helmチャート](charts/simworkflow/README.md) |
| 開発・検証する | [ソースからのビルド・テスト・リリース](docs/development.md)・[ワーカーの実行仕様](docs/execution.md)・[シミュレーターの改造](templates/simulators/README.md) |

[全ガイドと用語](docs/README.md) · [トラブル対応](docs/connections.md) · [SimScopeでリアルタイム表示・ログ再生（任意）](docs/simscope.md) · [GitHub Releases](https://github.com/shima004/SimWorkflow/releases)
