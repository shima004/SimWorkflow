# 最初の実験

1構成・1マップ・1シードで5ステップ実行し、スコアを取得します。

既存環境では、管理者にエージェントのイメージ参照・ランタイムと登録済みマップの名前・バージョンを確認します。

## 1. 接続と実行環境を確認する

[インストール](installation.md) と [接続設定](configuration.md) を済ませ、次を実行します。

```sh
simworkflow config check --connect
```

Argo・S3・レジストリの読み取り確認がすべて `OK` になったら次へ進みます。

実行用ServiceAccountが `simworkflow` 以外なら、送信時に `--service-account NAME` を付けます。クラスタやS3を用意する場合は [実行環境の準備](distribution.md) を参照してください。

## 2. マップを選ぶか登録する

登録済みのマップは `simworkflow map list --format text` で名前を、`simworkflow map list --name my-map --format text` でバージョンを確認し、手順3へ進みます。

新しく登録する場合は [マップのディレクトリ構成](maps.md#登録する) に従い、RCRSマップの `map/` と、参照ファイルを含む `config/` を `my-map/` の下に置きます。

```sh
simworkflow map register --name my-map --version v1 --path ./my-map
simworkflow map inspect --name my-map --version v1
```

同じ名前・バージョンは更新できません。

## 3. 実験YAMLを用意する

次の内容を `experiment.yaml` に保存し、`image` にJavaエージェントのイメージ参照、`maps` に手順2の名前とバージョンを指定します。自作の場合は [ビルド・登録](agent-build.md) で得たdigest付きの `image:` を使えます。

```yaml
apiVersion: simworkflow/v1alpha1
kind: Experiment
metadata:
  name: first-experiment
spec:
  simulator:
    image: ghcr.io/shima004/rcrs-server:v1.0.4
    resources: {cpu: 2, memory: 8Gi}
    parameters: {timesteps: 5}
  agents:
    - name: baseline
      runtime: java
      image: registry.example.com/my-team/agent-java:v1
      resources: {cpu: 2, memory: 4Gi}
  conditions:
    maps:
      - name: my-map
        versions: [v1]
    seeds: [1]
  execution:
    maxParallelRuns: 1
    timeout: 30m
  outputs:
    collect: [score, simulatorLogs, agentLogs]
```

Pythonの場合は [Pythonイメージ](../templates/agents/python/README.md) と `runtime: python` を指定します。モジュールは省略するとイメージ内の設定を使います。

`agents[].resources` は消防・警察・救急にそれぞれ適用されます。この例はシミュレーターと結果収集を含めて1 Podあたり9 CPU・20Gi＋256Miです。Argo executorなどの分も含めて1ノードに収まるよう、[種類別リソース](experiment-yaml.md#種類ごとの上書き) を調整してください。

## 4. 検証して送信する

```sh
simworkflow experiment validate -f experiment.yaml
simworkflow experiment plan -f experiment.yaml
```

ここまではオフラインです。`Total runs` が `1` なら送信します。

```sh
simworkflow experiment submit -f experiment.yaml
```

`submit` は登録マップのバージョンとハッシュを確定し、Workflow名を表示します。以降の `WORKFLOW_NAME` にその名前を指定します。

## 5. 進捗と結果を確認する

```sh
simworkflow experiment list
simworkflow experiment status --watch WORKFLOW_NAME
simworkflow experiment results WORKFLOW_NAME
simworkflow experiment download --include summary --stage simulation WORKFLOW_NAME
```

事前計算（`precompute`）と本実行（`simulation`）が終わり、Workflowが `Succeeded` になるまで監視します。`q` で監視だけを終了できます。テキスト表示には `status --watch --plain WORKFLOW_NAME` を使います。

`results` の `stage: simulation`・`phase: Succeeded` が本実行の成功を示します。`score` が取得したスコアです。ダウンロード先は既定で `artifacts/WORKFLOW_NAME/` となり、`<run-id>/simulation/summary.json` に同じ要約を保存します。`runs.csv` と `runs.json` で実行条件とファイルの対応を確認できます。5ステップでのスコアは動作確認用です。

- 失敗したら [進捗](progress.md#進捗の見方) と [トラブル対応](connections.md) を確認し、原因を解消して [再送信](retry.md) します。
- 途中で止めるには [停止時の注意](progress.md#実験を停止する) を確認し、`simworkflow experiment stop WORKFLOW_NAME` を実行します。
- 比較条件を増やすには [実験YAML](experiment-yaml.md)、ログを取得するには [ダウンロード](download.md) を参照してください。

[ドキュメント一覧へ](README.md)
