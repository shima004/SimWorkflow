# Javaエージェントのコンテナテンプレート

[adf-sample-agent-java](https://github.com/roborescue/adf-sample-agent-java) をベースにしたエージェント用です。
デフォルトはJava 21でビルドし、元の `launch.sh` で起動します。ビルドと起動に使うGradle・依存ライブラリはイメージに残します。
このテンプレート自体はエージェントのソースコードを含みません。

## 作成

1. このディレクトリの `Dockerfile`、`.dockerignore`、`simworkflow-runtime.gradle` を、エージェントリポジトリの `gradlew` があるディレクトリへコピーします。
2. 比較したいモジュールのJavaソースを `src/main/java` 以下に追加します。外部JARを使う場合は、元の `build.gradle` の依存設定に従って追加します。
3. エージェントの `gradle/wrapper/gradle-wrapper.properties` と `build.gradle` を確認し、Dockerfileの `JAVA_IMAGE` を対応するJDKへ合わせます。例えばGradle 7.3・Java 17のプロジェクトでは `ARG JAVA_IMAGE=eclipse-temurin:17-jdk` に変更します。
4. 同じディレクトリで次のコマンドを実行します。

```sh
simworkflow agent build --repository my-team/agent-java --tag v1 --push .
```

登録先は設定済みの `REGISTRY_URL` を使います。リポジトリ名は自分のチームに合わせて変更します。Docker CLI・Buildxと稼働中のDockerデーモンが必要です。認証やビルドのみの使い方は [ビルド・登録ガイド](../../../docs/agent-build.md) を参照してください。表示されたdigest付きの `image:` を実験YAMLに指定します。
ビルド時にGradle本体と依存ライブラリを取得するため、ネットワーク接続が必要です。
`simworkflow-runtime.gradle` は `config/module.cfg` の存在・行の形式・重複キーをビルド時に検査し、起動前に失敗するイメージの登録を防ぎます。同じキーは1回だけ記述してください。設定を追加して以前の値を上書きする場合は、元の行を置き換えます。

`simworkflow-runtime.gradle` は `runtimeClasspath` も解決し、実行時に必要な推移依存をイメージ内に取得します。コンパイルのみでは、テストのないプロジェクトの実行時依存は取得されないことがあります。
元のサンプルは一部の依存に `master-SNAPSHOT` を使用しています。実験を再現する際には、依存バージョンとイメージのダイジェストを固定してください。

## JDKとGradleの対応

コンテナ内でGradleを実行するJDKは、エージェントのGradleラッパーが対応するものを選びます。`sourceCompatibility`／`targetCompatibility` だけを変更しても、Gradle自体を起動するJDKは変わりません。

| Gradleを動かすJDK | 必要なGradle |
| --- | --- |
| Java 17 | 7.3以上 |
| Java 21 | 8.5以上 |

`Unsupported class file major version 65` がGradleの初期化スクリプトで発生する場合は、Java 21に未対応の古いGradleをJava 21で動かしていないか確認してください。Java 17用の既存エージェントであれば、まずベースイメージをJava 17に合わせます。Java 21が必要なエージェントはGradleラッパーも対応バージョンを使用します。依存JARの要求Javaバージョンにも合わせてください。CLIはGradleや依存バージョンを自動で変更しません。

依存に `master-SNAPSHOT` を指定した既存エージェントでは、依存先だけがJava 21へ移行している場合があります。その場合、JDKをJava 17へ変更すると `No matching variant ... compatible with Java 21` が発生します。依存指定を維持するならJDK 21、Gradle 8.5以上、`sourceCompatibility`／`targetCompatibility` のJava 21指定を揃え、ソースとの互換性をビルドで確認します。

詳細は [Gradle公式のJava互換表](https://docs.gradle.org/current/userguide/compatibility.html#java_runtime) を参照してください。

## コンテナの取り決め

| 項目 | パス・内容 |
| --- | --- |
| 作業ディレクトリ | `/app` |
| 元のモジュール設定 | `/app/config/module.cfg` |
| 元の起動設定 | `/app/config/launch.cfg` |
| 起動処理 | `/app/launch.sh -all` |
| 実験用設定の配置例 | `/experiment/module.cfg` |
| 実験用設定を選ぶ引数 | `-mc /experiment/module.cfg` |
| シミュレータ接続先の引数 | `-s simulator:27931` |

モジュール設定には、ロードできるクラス名を指定します。
`matrix` の候補をすべてイメージに含めれば、組み合わせごとの再ビルドは不要です。コードを変更した際は新しいイメージを作ります。

プラットフォームは元設定へ選択されたモジュールを反映し、`-mc` で指定して起動します。事前計算データは実験専用領域に保持し、本実行へ引き継ぎます。[実行手順](../../../docs/execution.md) を参照してください。
`java.maxHeapPercentage` を省略するとイメージの設定をそのまま使います。指定した場合のみ、SimWorkflow は起動時に Gradle init script を渡し、`launch`（`JavaExec`）の `maxHeapSize`、`-Xmx`、`-XX:MaxHeapSize` を[実験 YAML の割合](../../../docs/experiment-yaml.md#java-エージェントの最大ヒープ)から計算した値で上書きします。既存イメージの再ビルドは不要です。Gradle 自身のヒープとエージェントの `-Xms` は変更しません。

公開サンプルでDockerビルドに成功し、生成した設定をADFの `ModuleConfig` で読み込んで基準実装のクラスをロードできることを確認しています。
Argo上で事前計算、データを読み込む本実行、結果のS3保存も確認しています。
