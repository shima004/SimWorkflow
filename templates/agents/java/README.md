# Javaエージェントのコンテナテンプレート

[adf-sample-agent-java](https://github.com/roborescue/adf-sample-agent-java) をベースにしたエージェント用です。
既定のJDKはJava 21です。イメージ単体の起動には `launch.sh`、実験PodではGradleの `launch` タスクを使います。ビルドと起動に使うGradle・依存ライブラリはイメージに残します。
このテンプレート自体はエージェントのソースコードを含みません。

## 作成

1. このディレクトリの `Dockerfile`、`.dockerignore`、`simworkflow-runtime.gradle` を、エージェントリポジトリの `gradlew` があるディレクトリへコピーします。
2. 比較したいモジュールのJavaソースを `src/main/java` 以下に追加します。外部JARを使う場合は、元の `build.gradle` の依存設定に従って追加します。
3. エージェントの `gradle/wrapper/gradle-wrapper.properties` と `build.gradle` を確認し、Dockerfileの `JAVA_IMAGE` を対応するJDKへ合わせます。例えばGradle 7.3・Java 17のプロジェクトでは `ARG JAVA_IMAGE=eclipse-temurin:17-jdk` に変更します。
4. 同じディレクトリで次のコマンドを実行します。

```sh
simworkflow agent build --repository my-team/agent-java --tag v1 --push .
```

[ビルド・登録](../../../docs/agent-build.md) 後、表示されたdigest付きの `image:` を実験YAMLに指定します。元のサンプルは `master-SNAPSHOT` に依存するため、再現用には依存バージョンも固定します。

ビルド時にGradleと依存ライブラリをダウンロードします。`simworkflow-runtime.gradle` は `runtimeClasspath` の推移依存も取得し、`config/module.cfg` の存在・形式・重複キーを検査します。値を変更するときは元の行を置き換えます。

## JDKとGradleの対応

コンテナ内でGradleを実行するJDKは、エージェントのGradleラッパーが対応するものを選びます。`sourceCompatibility`／`targetCompatibility` だけを変更しても、Gradle自体を起動するJDKは変わりません。

| Gradleを動かすJDK | 必要なGradle |
| --- | --- |
| Java 17 | 7.3以上 |
| Java 21 | 8.5以上 |

- `Unsupported class file major version 65` が出たら、GradleラッパーがJava 21に対応しているか確認します。Java 17用のプロジェクトはベースイメージも17に合わせます。
- `No matching variant ... compatible with Java 21` が出たら、`master-SNAPSHOT` などの依存先が要求するJDKを確認します。Java 21が必要ならGradle 8.5以上を使い、`sourceCompatibility` と `targetCompatibility` も21に合わせます。

詳細は [Gradle公式のJava互換表](https://docs.gradle.org/current/userguide/compatibility.html#java_runtime) を参照してください。

## コンテナの取り決め

| 項目 | パス・内容 |
| --- | --- |
| 作業ディレクトリ | `/app` |
| 元のモジュール設定 | `/app/config/module.cfg` |
| 元の起動設定 | `/app/config/launch.cfg` |
| イメージの既定の起動処理 | `./launch.sh -all` |
| 実験時の起動処理 | `./gradlew --offline --no-daemon launch` に `--args` で `adf.impl.DefaultLoader` と引数を渡す |
| 実験用設定の配置例 | `/work/modules/<role>/module.cfg` |
| 実験用設定を選ぶ引数 | `-mc /work/modules/<role>/module.cfg` |
| シミュレーター接続先の引数 | `-s localhost:27931` |

[ワーカー](../../../internal/worker/agent.go) は種類ごとに人数（`-t`）、事前計算の有無（`-pre`）、チーム名（`-tn`）を渡します。`launch.sh` だけに追加した処理は実験Podでは実行されません。

`matrix` の候補クラスをすべてイメージに含めると、構成ごとの再ビルドは不要です。[実行時](../../../docs/execution.md) にワーカーが元設定へ選択したモジュールを反映します。

`java.maxHeapPercentage` を省略するとイメージの設定をそのまま使います。指定した場合のみ、SimWorkflow は起動時に Gradle init script を渡し、`launch`（`JavaExec`）の `maxHeapSize`、`-Xmx`、`-XX:MaxHeapSize` を[実験YAML の割合](../../../docs/experiment-yaml.md#java-エージェントの最大ヒープ)から計算した値で上書きします。既存イメージの再ビルドは不要です。Gradle 自身のヒープとエージェントの `-Xms` は変更しません。

公開サンプルでDockerビルドに成功し、生成した設定をADFの `ModuleConfig` で読み込んで基準実装のクラスをロードできることを確認しています。
Argo上で事前計算、データを読み込む本実行、結果のS3保存も確認しています。
