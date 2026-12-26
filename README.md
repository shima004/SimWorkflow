# SimWorkflow

SimWorkflowは、RoboCup Rescue Simulationの比較実験をYAMLで定義し、Argo Workflowsで実行するCLIです。

## まず実行計画を試す

[CLIをインストール](docs/installation.md) したら、このリポジトリのルートで次を実行します。接続設定、Go、Dockerは不要です。

```sh
simworkflow --version
simworkflow experiment validate -f examples/experiments/module-comparison.yaml
simworkflow experiment plan -f examples/experiments/module-comparison.yaml
```

[この例](examples/experiments/module-comparison.yaml) は3構成 × 1マップ × 3シードで `Total runs: 9` です。送信前にイメージ・マップ・モジュールを自分の環境に合わせてください。

## 目的に合わせて進む

| 利用場面 | 読む順序 |
| --- | --- |
| 初めてクラスタで実行する | [接続先を設定](docs/configuration.md) → [認証情報を登録](docs/credentials.md) → [5ステップの実験でスコアを取得](docs/quickstart.md) |
| 比較実験を設計する | [エージェントをビルド・登録](docs/agent-build.md) → [マップを登録](docs/maps.md) → [実験YAMLでモジュール・パラメーター・リソースを指定](docs/experiment-yaml.md) |
| 実行を管理する | [進捗・停止・スコア比較](docs/progress.md) → [選択した実行を再送信](docs/retry.md) → [結果を取得](docs/download.md)・[再現用ZIPを保存](docs/reproduction.md) |
| 実行基盤を運用する | [構成と権限](docs/distribution.md) → [K3sとAnsible](docs/k3s-cluster.md)（クラスタがない場合）→ [Helmチャート](charts/simworkflow/README.md) |
| 開発・検証する | [ソースからのビルド・テスト・リリース](docs/development.md)・[ワーカーの実行仕様](docs/execution.md)・[シミュレーターの改造](templates/simulators/README.md) |

実験にはArgo Workflowsを導入したKubernetesクラスタ、S3互換サービス、実行ノードから取得できるコンテナイメージが必要です。自分で `agent build` を使う場合はDockerも用意してください。

[全ガイドと用語](docs/README.md) · [トラブル対応](docs/connections.md) · [SimScopeでリアルタイム表示・ログ再生（任意）](docs/simscope.md) · [GitHub Releases](https://github.com/shima004/SimWorkflow/releases)
