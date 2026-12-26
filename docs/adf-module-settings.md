# エージェントのモジュール切り替え

実験YAMLで指定したモジュールを、Java／Pythonエージェントの設定へ反映する方法です。候補となる実装はエージェントイメージに含めます。

## 設定ファイルとキー

| 対象 | モジュール設定 | 設定ファイルの指定方法 |
| --- | --- | --- |
| Java | `config/module.cfg`。`キー : 実装クラス名` | Gradleの `launch` 経由でローダーに `-mc FILE` を渡す |
| Python | `config/module.yaml`。ネストしたYAML | `config/launcher.yaml` の `adf.agent.moduleconfig.filename` |

PythonのModuleConfigはネストをドット区切りに変換します。Java・PythonともSampleRoadDetectorのキーは `SampleRoadDetector.PathPlanning` と `SampleRoadDetector.Clustering` です。SearchやExtActionなど、利用箇所ごとに参照キーを確認してください。

## 実行時の適用

実験YAMLの `modules`・`matrix.modules`・`matrix.groups.<グループ名>[].modules` では、ADFが実際に参照する設定キーを使います。

Javaエージェントの指定例（エージェント定義の抜粋）:

```yaml
modules:
  SampleRoadDetector.Clustering: adf.impl.module.algorithm.KMeansClustering
matrix:
  modules:
    SampleRoadDetector.PathPlanning:
      - adf.impl.module.algorithm.DijkstraPathPlanning
      - my_team.module.algorithm.CustomPathPlanning
```

`my_team.module.algorithm.CustomPathPlanning` は独自実装の仮名です。
Pythonでも同じ設定キーを使えますが、候補の値にはPythonのインポートパスを指定します。
サンプルの値は `adf_core_python.implement.module.algorithm.a_star_path_planning.AStarPathPlanning` です。

複数のキーをセットで切り替える場合は [グループ指定](experiment-yaml.md#複数モジュールをセットで組み合わせる) を使用します。

ワーカーはイメージ内の元設定に選択した値を反映し、最終設定を結果に保存します。各候補は必要なインターフェースを満たし、コンテナ内でロードできる実装を用意します。

## ローカルで設定ファイルを生成する

リポジトリのルートで実行します。接続設定は不要です。マップやシードが異なっても設定はモジュール構成ごとに1つです。

```sh
# Javaエージェント: 3構成の.cfgとmanifest.jsonを生成
simworkflow experiment modules \
  -f examples/experiments/module-comparison.yaml \
  --agent comparison \
  --base examples/module-configs/java.cfg \
  --format java --output-dir /tmp/module-configs-java

# Pythonエージェント: 2構成の.yamlとmanifest.jsonを生成
simworkflow experiment modules \
  -f examples/experiments/python-module-comparison.yaml \
  --agent python-comparison \
  --base examples/module-configs/python.yaml \
  --format python --output-dir /tmp/module-configs-python
```

出力先には新しいディレクトリ名を指定します。
元設定に存在しないキー、Javaの重複キー、Pythonの重複・曖昧なキーはエラーです。Pythonのアンカー・エイリアス・マージキーには対応していません。
`manifest.json` には各ファイルと、実行計画に共通する構成ID・エージェント名・イメージ・モジュール設定・リソース設定を記録します。
同梱の元設定は最小例です。実験前には `--base` に実際の設定を指定し、`my_team` や `src.my_team` をイメージ内の実装に置き換えます。配置は [Java](../templates/agents/java/README.md)・[Python](../templates/agents/python/README.md) を参照してください。

グループの設定生成は次の例で試せます。4構成の設定と、選択したグループ名を含むマニフェストを作ります。

```sh
simworkflow experiment modules \
  -f examples/experiments/grouped-modules.yaml \
  --agent grouped-python \
  --base examples/module-configs/grouped-python.yaml \
  --format python --output-dir /tmp/grouped-module-configs
```

## 参考：確認したサンプルとソース

以下は設定方式を確認した時点のソースです。Pythonのuvテンプレートの対象・依存バージョンは [Pythonテンプレート](../templates/agents/python/README.md) を参照してください。

Javaエージェントの根拠:

- [module.cfg](https://github.com/roborescue/adf-sample-agent-java/blob/e9339b10a5188ae15747fba836b6ea035b3b570d/config/module.cfg)
- [launch.sh](https://github.com/roborescue/adf-sample-agent-java/blob/e9339b10a5188ae15747fba836b6ea035b3b570d/launch.sh)
- [SampleRoadDetector.java](https://github.com/roborescue/adf-sample-agent-java/blob/e9339b10a5188ae15747fba836b6ea035b3b570d/src/main/java/sample_team/module/complex/SampleRoadDetector.java)

Pythonエージェントの根拠:

- [module.yaml](https://github.com/adf-python/adf-sample-agent-python/blob/042a3477fb60f388e277e691dc2035e1a6555807/config/module.yaml)
- [launcher.yaml](https://github.com/adf-python/adf-sample-agent-python/blob/042a3477fb60f388e277e691dc2035e1a6555807/config/launcher.yaml)
- [main.py](https://github.com/adf-python/adf-sample-agent-python/blob/042a3477fb60f388e277e691dc2035e1a6555807/main.py)
- [SampleRoadDetector](https://github.com/adf-python/adf-sample-agent-python/blob/042a3477fb60f388e277e691dc2035e1a6555807/src/sample_team/sample_road_detector.py)
- [ADF CoreのModuleConfig](https://github.com/adf-python/adf-core-python/blob/c5eaf8d2dae07c0bb1a3227efca9effd4fca110b/src/adf_core_python/core/agent/config/module_config.py)

[ドキュメント一覧へ](README.md)
