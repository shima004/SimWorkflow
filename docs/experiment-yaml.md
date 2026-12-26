# 実験定義YAML v1alpha1

比較条件、リソース、収集する結果を定義します。完全な最小例は [クイックスタート](quickstart.md#3-実験yamlを用意する) にあります。

以下の例は設定の抜粋です。編集後に構文と実行回数を確認します。

```sh
simworkflow experiment validate -f experiment.yaml
simworkflow experiment plan -f experiment.yaml
```

## サンプルを選ぶ

接続設定なしで実行計画を試せます。リポジトリのルートで次を実行すると、3構成 × 1マップ × 3シードで `Total runs: 9` と表示されます。

```sh
simworkflow experiment plan -f examples/experiments/module-comparison.yaml
```

| 定義 | 確認する内容 | 実行数 |
| --- | --- | ---: |
| [precompute-baseline.yaml](../examples/experiments/precompute-baseline.yaml) | 事前計算、種類別リソース、Javaヒープ | 1 |
| [module-comparison.yaml](../examples/experiments/module-comparison.yaml) | Javaのモジュール比較 | 9 |
| [python-module-comparison.yaml](../examples/experiments/python-module-comparison.yaml) | Pythonのモジュール比較 | 6 |
| [grouped-modules.yaml](../examples/experiments/grouped-modules.yaml) | セットの組み合わせと [スコア比較](progress.md#組み合わせごとのスコアを比較する) | 4 |
| [registered-maps.yaml](../examples/experiments/registered-maps.yaml) | 登録済みマップのバージョン指定と `latest` | 6 |

送信前にイメージとマップを利用環境に合わせ、独自モジュールの仮名を実装済みのクラスに変更します。Javaの例にはADFが参照する設定キーを使用しています。標準の [シミュレーターの起動仕様](simulator.md) も確認してください。

## 基本構造

| 項目 | 必須・省略時 | 内容 |
| --- | --- | --- |
| `apiVersion` | 必須 | `simworkflow/v1alpha1` |
| `kind` | 必須 | `Experiment` |
| `metadata.name` | 必須 | 実験名 |
| `metadata.description` | 任意 | 説明 |
| `spec.simulator.image` | 必須 | シミュレーターのイメージ |
| `spec.simulator.resources` | 必須 | シミュレーターのCPU・メモリ |
| `spec.simulator.java.maxHeapPercentage` | 任意。イメージの設定を維持 | メモリ上限の 1〜100%（整数）を[標準サーバーの既定比率で配分](simulator.md#サーバーの最大ヒープ) |
| `spec.simulator.parameters.timesteps` | 任意。マップの設定を使用 | 正の整数、最大2,147,483,647 |
| `spec.agents` | 1件以上 | エージェント定義。各定義の `name`・`image`・`resources` は必須 |
| `spec.agents[].runtime` | 任意。`java` | `java` または `python` |
| `spec.agents[].java.maxHeapPercentage` | 任意。イメージの設定を維持 | Java のみ。メモリ上限に対する最大ヒープの割合（1〜100 の整数） |
| `spec.conditions.maps` | 1件以上 | `name` と登録済みの `versions` 配列、または直接参照の `source` |
| `spec.conditions.seeds` | 1件以上 | 重複のない整数配列 |
| `spec.execution.skipPrecompute` | 任意。既定は `false` | `true` にすると本実行だけを起動する |
| `spec.execution.maxParallelRuns` | 必須 | 同時実行Pod数の上限。正の整数 |
| `spec.execution.timeout` | 必須 | 事前計算から本実行までの合計制限時間。`30m` など |
| `spec.execution.collectorResources` | 任意。1 CPU・256Mi | 結果収集用のCPU・メモリ |
| `spec.outputs.collect` | 1件以上 | `score`・`simulatorLogs`・`agentLogs` から選ぶ |

エージェント定義、マップ、シードを組み合わせて実行します。
`agents` は比較対象の一覧です。配列の全エージェントを1回のシミュレーションに同時投入する意味ではありません。
エージェント名は実験内で一意とします。登録マップは同じ名前でもバージョンが異なれば指定できます。

サービスの接続先・認証情報は [接続設定](configuration.md) と [OSの資格情報ストア](credentials.md) で管理し、この実験YAMLには含めません。
マップの登録、`ref`・`versions: [latest]` の解決、SHA-256の固定、ステップ数の変更は [マップの運用](maps.md) を参照してください。
マップの `s3://bucket/key` はS3オブジェクトの参照先です。結果の保存先バケットを指定する `S3_BUCKET` とは別に、参照するバケットを表します。

## CPU・メモリ

シミュレーターとエージェントのそれぞれに `resources.cpu` と `resources.memory` を指定します。

```yaml
spec:
  simulator:
    image: registry.example.com/rescue-simulator:v1
    resources:
      cpu: 2
      memory: 4Gi

  agents:
    - name: comparison
      image: registry.example.com/rescue-agent:v1
      resources:
        cpu: 4
        memory: 8Gi
```

| 項目 | 指定方法 | 例 |
| --- | --- | --- |
| `resources.cpu` | コア相当のCPU量を表す正の数値。小数も可。最小値・刻みは `0.001` コア | `2`、`0.5` |
| `resources.memory` | 正の整数と単位 `Mi` または `Gi` を組み合わせた文字列 | `512Mi`、`4Gi` |

シミュレーターと各エージェントの両方でCPU・メモリが必須です。

Argo Workflowへの変換では、それぞれのコンテナの `resources.requests` と `resources.limits` の両方に同じ値を設定します。
CPU量の指定は専用の物理コアを占有する指定ではありません。単位と制限の動作は [Kubernetesのリソース管理](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/) に従います。

エージェントのリソース指定は、その定義から展開されるすべてのモジュール構成に共通で適用します。
各種類のコンテナ内に複数のエージェントプロセスがある場合、指定値はその種類全体の合計です。
リソース量は組み合わせの軸には含めず、実行回数を変えません。

例で種類別の上書きを省略すると、1回の実行にシミュレーター2 CPU・4Gi、各種類のエージェント4 CPU・8Giを割り当てます。
3種類の合計を含めて14 CPU・28Gi、4回同時実行では56 CPU・112Giです。結果収集などの補助コンテナに必要なリソースはこの計算に含みません。

サーバーと Java エージェントは、それぞれ `java.maxHeapPercentage` を指定した場合に限り、各コンテナのメモリ上限から最大ヒープを計算します。

### 種類ごとの上書き

```yaml
resources:
  cpu: 2
  memory: 4Gi
resourcesByRole:
  fireBrigade:
    cpu: 2
    memory: 4Gi
  policeForce:
    cpu: 1
    memory: 2Gi
  ambulanceTeam:
    cpu: 4
    memory: 8Gi
```

`resourcesByRole` はエージェント定義内に指定します。各上書きはCPU・メモリの両方を必須とし、省略した種類は `resources` を使用します。
`resources` は引き続き必須です。3種類を別コンテナで起動し、各種類の全個体が指定値を共有します。

| キー | 同じコンテナで動作する対象 |
| --- | --- |
| `fireBrigade` | 消防隊と消防署 |
| `policeForce` | 警察隊と警察署 |
| `ambulanceTeam` | 救急隊と救急センター |

各種類のリソースは所属するセンターと共有し、事前計算と本実行で同じ設定を使います。
種類別リソースも構成ID・run IDの生成対象になり、結果の実行条件として保存します。

### Java エージェントの最大ヒープ

`spec.agents[]` の各項目で割合を指定できます。`runtime` 省略時も Java として扱います。Python では `java` を指定できません。

```yaml
- name: baseline
  runtime: java
  image: registry.example.com/my-team/agent-java:v1
  java:
    maxHeapPercentage: 90
  resources: {cpu: 2, memory: 4Gi}
  resourcesByRole:
    policeForce: {cpu: 1, memory: 2Gi}
```

事前計算・本実行とも、種類ごとのメモリ上限に割合を掛け、MiB 未満を切り捨てます。計算後の最小値は1MiBです。上の例では警察が `-Xmx1843m`、消防と救急がそれぞれ `-Xmx3686m` です。

**90% でも OOMKilled になる可能性があります。** 同じコンテナで Gradle、JVM のヒープ外メモリ、スレッドスタックなどもメモリを使います。余裕が足りない場合は割合を下げてください。`-Xms` は変更しないため、既存の初期ヒープが計算後の最大ヒープを超えると JVM は起動できません。

割合を省略するとイメージのヒープ設定を使います。指定した割合は実行計画、構成ID、run IDに反映されます。

## 固定モジュールと組み合わせ

各エージェントに `name` と `image` を指定します。
`runtime` に `java` または `python` を指定し、起動方法と事前計算データの配置を選びます。省略時は `java` です。
`modules` には固定するモジュールを、`matrix.modules` には1つずつ切り替えるモジュールの候補を指定します。複数モジュールをまとめて切り替える場合は `matrix.groups` を使います。
モジュールのキーは差し替え箇所、値は実装の識別子を表す文字列です。Javaではクラス名、Pythonではインポートパスを指定します。

```yaml
agents:
  - name: comparison
    image: registry.example.com/rescue-agent:v1
    resources:
      cpu: 4
      memory: 8Gi
    modules:
      SampleRoadDetector.Clustering: adf.impl.module.algorithm.KMeansClustering
    matrix:
      modules:
        SampleRoadDetector.PathPlanning:
          - adf.impl.module.algorithm.DijkstraPathPlanning
          - my_team.module.algorithm.CustomPathPlanning
```

この例では、固定したClusteringと、2種類のPathPlanningを組み合わせた2構成を生成します。
`matrix` を省略したエージェントは、固定設定の1構成として扱います。

`matrix.modules` の各候補配列の直積から全構成を生成します。たとえばpathPlanningが2候補、clusteringが2候補なら4構成です。
`matrix` にはモジュール軸またはグループを1つ以上指定します。各軸には異なる実装を1件以上列挙します。

## 複数モジュールをセットで組み合わせる

`matrix.groups` は、グループ内のモジュールをまとめて選び、グループ間の直積を作ります。以下はエージェント定義内の抜粋です。キー・実装名は説明用です。

```yaml
matrix:
  groups:
    A:
      - name: a1
        modules:
          Agent.PathPlanning: impl.A1.PathPlanning
          Agent.Clustering: impl.A1.Clustering
      - name: a2
        modules:
          Agent.PathPlanning: impl.A2.PathPlanning
          Agent.Clustering: impl.A2.Clustering
    B:
      - name: b1
        modules:
          Agent.Search: impl.B1.Search
          Agent.TargetSelection: impl.B1.TargetSelection
      - name: b2
        modules:
          Agent.Search: impl.B2.Search
          Agent.TargetSelection: impl.B2.TargetSelection
```

この例では各セットを保ったまま、AとBから1候補ずつ選んで4構成を作ります。

- グループ名・候補名は1～63文字のASCII英数字・アンダースコア・ハイフンで、先頭は英字です。大文字・小文字は区別します。
- グループごとに1つ以上の候補を指定します。候補名と、モジュール・DevelopDataの組み合わせはそれぞれグループ内で一意にします。
- 各候補には `modules` または `developData` を1項目以上指定し、同じグループの全候補でそれぞれのキーを揃えます。
- 各モジュールキーは、固定設定・単独のモジュール軸・いずれかのグループのうち1か所で指定します。

グループ2候補 × グループ3候補 × 単独モジュール2候補なら、除外前は12構成です。さらにマップ数とシード数を掛けます。

選択名は `configuration.groups`、`manifest.json`、TUI詳細、`experiment results` で確認できます。旧helperの要約に選択名がない場合、`results` は計画から補完します。ダウンロード時は `--include plan,summary` で計画も取得します。

完全なPython向け定義と設定生成用の元設定は [grouped-modules.yaml](../examples/experiments/grouped-modules.yaml) と [grouped-python.yaml](../examples/module-configs/grouped-python.yaml) を参照してください。イメージ・マップを自分の環境へ合わせて変更します。

## DevelopDataでパラメータを比較する

ADFのモジュールが `DevelopData` から読み取るキーを指定します。固定値は `spec.agents[].developData` に、比較候補は `matrix.groups` の `developData` に記述します。候補には `modules` と `developData` を併記できます。

```yaml
# spec.agents[] の項目に追加
matrix:
  groups:
    road-frequency:
      - name: low
        developData:
          ImportantRoadExtractor.minFrequency: 10
      - name: high
        developData:
          ImportantRoadExtractor.minFrequency: 15
```

この例では、1マップ・1シードにつき、同じイメージで閾値だけが異なる2実行を作ります。各値には文字列・真偽値・数値・それらの一次元配列を指定できます。同じキーを固定値と候補、または別グループに重複して指定できません。候補の除外は `matrix.exclude[].groups` で候補名を指定します。

ワーカーはイメージ内のDevelopData用JSONを読み、指定したキーを上書きします。Javaでは `config/launch.cfg`、Pythonでは `config/launcher.yaml` の `adf.develop.filename` を参照します。参照先の指定がない場合は `config/develop.json` があれば読みます。Javaで `adf.develop.data` を設定している場合は、先に値をJSONファイルに移してください。

確定した上書き値は実行計画・結果要約・再現用ZIPに残ります。事前計算と本実行の結果バンドルには、起動した種類ごとの最終JSONを `modules/<role>/develop.json` として保存します。実行にはDevelopData対応helperが必要です。Pythonエージェントでこの設定を使う場合は、ADF Core Python v0.2.18以降を使用してください。ワーカーは `adf.develop.flag` を有効にし、生成したJSONを `adf.develop.filename` で指定します。

## 組み合わせの除外

`matrix.exclude` で、実行しない構成を指定します。

```yaml
exclude:
  - modules:
      SampleRoadDetector.PathPlanning: adf.impl.module.algorithm.DijkstraPathPlanning
      SampleRoadDetector.Clustering: my_team.module.algorithm.CustomClustering
```

1つの除外条件に記述された項目がすべて一致した構成を除外します。
複数の除外条件がある場合は、いずれかに一致した構成を除外します。
一部のモジュールだけを指定した場合、その他のモジュールの値にかかわらず一致した構成を除外します。
比較は実装識別子の完全一致です。

除外条件の `modules` には、`matrix.modules` またはグループ内に存在するモジュールキーと候補の値を指定します。固定の `modules` だけに存在するキーは使えません。
セット名で除外する場合は `groups` を指定します。

```yaml
exclude:
  - groups: {A: a1, B: b2}
```

この例では `A=a1` かつ `B=b2` の構成だけを除外します。

除外条件には定義済みの候補を指定し、各エージェントに少なくとも1構成を残します。

## マップの複数バージョン

登録マップは1バージョンでも `versions` 配列で指定します。

```yaml
conditions:
  maps:
    - name: america04
      versions: [v1, v2, v3]
  seeds: [42, 7]
```

`america04` の3バージョン × 2シードで各構成6実行です。進捗画面では `america04@v1`、JSON計画では各runの `version` で区別します。

登録マップには `versions`、S3の直接参照には `source` と任意の `sha256` を使います。マップ登録と `latest` の扱いは [マップの運用](maps.md) を参照してください。

## 実行回数と結果

総実行回数は、次の式で求めます。

```text
全エージェントの除外後の構成数の合計 × マップ数 × シード数
```

[module-comparison.yaml](../examples/experiments/module-comparison.yaml) は（2候補 × 2候補 − 除外1構成）× 1マップ × 3シードで9実行です。`maxParallelRuns` は並列数だけを変えます。

マップとシードはそれぞれ1件以上指定します。登録マップは名前とバージョンの組み合わせ、直接参照は名前、シードは値がそれぞれ一意になるようにします。
各シードで1回ずつ実行します。反復回数を別に指定する項目はありません。

`experiment plan -f experiment.yaml --format json` でリソースやマップを含む計画を確認できます。全組み合わせを展開し、送信時に定義サイズ・設定容量・署名付きURLの期限を検査します。

## 事前計算を省略する

事前計算データがなくても動くエージェントの場合は、実験全体で本実行だけを起動できます。

```yaml
spec:
  execution:
    skipPrecompute: true
    maxParallelRuns: 4
    timeout: 30m
```

本実行Podの準備開始時から `timeout` を計測します。再送信と再現用ZIPにもこの設定を引き継ぎます。`io.simworkflow.skip-precompute=v1` を持つ対応helperが必要です。

## 実行の制限と結果収集リソース

`maxParallelRuns` は同時実行Pod数の上限です。事前計算と本実行を含み、各実行では順番に起動します。`timeout` は事前計算Podの準備開始から本実行完了までの合計で、データ転送・段階間の待機・本実行の自動再試行も含みます。本実行の開始でリセットしません。

結果収集コンテナ `main` のCPU・メモリは `spec.execution.collectorResources` で指定します。省略時はCPU 1コア・メモリ256Miです。事前計算と本実行の両方に適用し、requestsとlimitsに同じ値を設定します。

```yaml
spec:
  execution:
    maxParallelRuns: 4
    timeout: 45m
    collectorResources: { cpu: 1, memory: 256Mi }
```

並列数を決める際は結果収集のリソースも含めます。

タイムアウトは秒に換算して正の整数になる期間（`30m`・`2h` など）で指定します。署名付きURLの期限から、送信時には実験全体の所要時間見積もりにも上限を設けます。[実行時の期限と容量制限](execution.md) を参照してください。

## 収集するスコアとログ

```yaml
spec:
  outputs:
    collect: [score, simulatorLogs, agentLogs]
```

| 値 | 内容 |
| --- | --- |
| `score` | 本実行の最終スコアを要約へ記録する |
| `simulatorLogs` | カーネル・サーバーのログと、SimScopeで再生する `rescue.log.7z` を収集する |
| `agentLogs` | 消防・警察・救急のエージェントログを収集する |

収集対象は送信時に確定します。障害調査やSimScopeでの再生に必要なログを含めてください。

要約・設定・事前計算データの保存と、Pod削除後に取得できる範囲は [実行と結果保存](execution.md#結果の保存) を参照してください。

## 検証と計画の識別子

実験名・エージェント名・マップ名は、小文字英数字とハイフンによる1–63文字とし、先頭と末尾は英数字にします。
モジュールキーと実装識別子には、ドット区切りの識別子を指定します。
CPUは引用符のない数値で指定し、JSON計画では精度を維持するため文字列で出力します。

グループ名の辞書順、単独モジュール軸名の辞書順で軸を並べ、それぞれの候補の記述順、マップの記述順、シードの記述順に展開します。
各構成に `config-...`、各実行に `run-...` のIDを付け、解決後の設定から生成します。
登録マップを使う場合、オフラインの `plan` が示すrun IDは暫定値です。送信後の絞り込みには `status` または `results` で確認した値を使います。

同じ計画は同じIDになります。グループの選択名もIDに含みます。送信ごとの履歴は別途発行する実行IDで区別します。

## エージェントイメージの準備

ADFの設定キーは [モジュール切り替え](adf-module-settings.md)、元設定の配置と起動契約は [Java](../templates/agents/java/README.md)／[Python](../templates/agents/python/README.md) を参照してください。
候補の実装はイメージに含めます。[マップの形式](maps.md)・[実行順序と結果の保存先](execution.md) も参照してください。

任意の起動コマンド、実験間の事前計算キャッシュ共有には対応していません。

[ドキュメント一覧へ](README.md)
