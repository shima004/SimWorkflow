# SimWorkflow 利用ガイド

## 初めて使う

クラスタがなくても [サンプルで実行計画を確認](experiment-yaml.md#サンプルを選ぶ) できます。既存の実行環境を使う場合は、次の順に進めてください。

1. [インストール](installation.md)：OS・CPUに合うCLIを配置する。
2. [接続設定](configuration.md)：管理者から受け取ったArgo・S3・レジストリの接続先を設定する。
3. [認証情報の管理](credentials.md)：OSの資格情報ストアへ認証情報を登録する。
4. [最初の実験](quickstart.md)：1構成・1マップ・1シードで実行し、結果を取得する。

実行環境を用意する場合は [運用者・開発者向け](#運用者開発者向け) を参照してください。

## 実験を設計する

| 目的 | ガイド |
| --- | --- |
| エージェントイメージを作って登録する | [ビルド・登録](agent-build.md)・[Java](../templates/agents/java/README.md)・[Python](../templates/agents/python/README.md) |
| マップを登録・一覧表示する | [マップ](maps.md) |
| 比較条件やCPU・メモリを指定する | [実験YAML](experiment-yaml.md)・[サンプルと実行回数](experiment-yaml.md#サンプルを選ぶ) |
| モジュールを切り替える、設定をローカルで確認する | [モジュール切り替え](adf-module-settings.md) |

## 実験を管理して結果を使う

| 目的 | ガイド |
| --- | --- |
| 実験を一覧表示・停止する、進捗とスコアを見る | [実験の管理・進捗](progress.md) |
| グループごとのスコア差をCSVで取得する | [compare](progress.md#組み合わせごとのスコアを比較する) |
| スコア・ログなど必要な結果を取得する | [ダウンロード](download.md) |
| 失敗分や指定した実行を再送信し、結果をまとめる | [再送信と結果の統合](retry.md) |
| 実験を別環境で再実行するために保存する | [再現用ZIP](reproduction.md) |
| シミュレーションをブラウザで見る | [SimScope連携（任意）](simscope.md) |
| 接続や実行の問題を調べる | [トラブル対応](connections.md) |
| 実行順序・保存先・制限を調べる | [実行と結果保存](execution.md) |
| S3使用量を調べて終了済み実験を削除する | [使用量](connections.md#s3-の使用量を確認する)・[削除対象と手順](execution.md#実験と保存データを削除する) |

## このガイドの読み方

コマンド例の接続先やイメージ名は自分の環境に合わせます。`examples/` を使う例はリポジトリのルートで実行します。

```sh
# 全体オプション → コマンド → コマンドのオプション → Workflow名
simworkflow --config ./config.local.yaml experiment status --watch WORKFLOW_NAME
```

`--config`・`--env-file` はコマンドの前、`--watch` などはWorkflow名の前に置きます。`credentials set registry --auth token` は対象名の後に認証方式を指定します。サブコマンドによっては `--help` にも [接続設定](configuration.md#コマンド別の接続要件) が必要です。

| 用語・表記 | 意味 |
| --- | --- |
| 実験 | YAMLに定義した比較条件全体 |
| 構成 | エージェント定義に、固定のモジュール・DevelopDataと比較用に選択した候補を適用したもの |
| 実行（run） | 1構成 × 1マップバージョン × 1シード。既定では事前計算と本実行の2段階。[本実行のみ](experiment-yaml.md#事前計算を省略する) も可能 |
| `WORKFLOW_NAME` | 送信時に表示されるArgoのWorkflow名。監視・結果取得・停止に指定する |
| `RUN_ID` / run ID | `run-...` 形式の実行計画上の識別子。`status`・`results` で確認し、結果の絞り込みに使う |
| 実行ID（execution ID） | 送信ごとに発行する実験全体の識別子。再送信でも新しくなり、S3の保存先を分ける |
| helper（ワーカー） | 実行Pod内で起動管理・データの受け渡し・結果保存を行うイメージ。通常はCLIの既定値を使う |
| TUI | ターミナル内でキー操作できる画面 |

## 運用者・開発者向け

| 目的 | ガイド |
| --- | --- |
| LinuxノードにK3sを導入する | [導入手順](k3s-cluster.md)・[Ansible](../ops/ansible/README.md) |
| CIや複数環境で使う | [設定の優先順位](configuration.md#読み込み方式と優先順位)・[環境変数とCI](credentials.md#環境変数とci) |
| クラスタ・S3・レジストリ・権限を用意する | [実行環境の準備](distribution.md)・[Helmチャート](../charts/simworkflow/README.md) |
| 改造したシミュレーターを使う | [カスタムシミュレーター](../templates/simulators/README.md)・[起動仕様](simulator.md) |
| ソースからビルド・検証する、CLI・helperを公開する | [開発ガイド](development.md) |

[プロジェクトのREADMEへ戻る](../README.md)
