# シミュレーターの実行仕様

既定の実験サンプルは `ghcr.io/shima004/rcrs-server:v1.0.4` を使用します。
自分で改造したサーバーを使う場合は、[カスタムシミュレーターの作成ガイド](../templates/simulators/README.md) を参照してください。
このページは、マップやカスタムイメージを準備する方向けに、標準イメージの起動条件とリソースの注意点をまとめたものです。Argoによる事前計算・本実行の流れは [実行手順](execution.md) にまとめています。

## 標準イメージの起動条件

| 項目 | 値 |
| --- | --- |
| プラットフォーム | `linux/amd64` |
| 実行ユーザー | `rcrs` |
| 作業ディレクトリ | `/opt/rcrs-server` |
| エントリーポイント | `java -jar /opt/rcrs-server/jars/rcrs-server-launcher.jar` |
| 既定の引数 | `comprun --nogui` |
| エージェント接続ポート | `27931/tcp` |
| 元のマップ | `/opt/rcrs-server/maps` |
| ログ保存用ボリューム | `/opt/rcrs-server/logs` |
| ソースのリビジョン | `7475b52ff49178f5f29c7c8b8e126bc1c5b3b395` |

## マップと設定の渡し方

起動引数の構成例です。`/experiment` 以下は実験ごとに準備するパスであり、イメージに元からあるパスではありません。

```text
comprun --nogui
  --map /experiment/scenario/map
  --config /experiment/scenario/config
  --log /experiment/logs
  --team comparison
```

`--map` は地理データのディレクトリ、`--config` は `kernel.cfg` を含む設定ディレクトリです。
マップの配布物には、この2つを用意する必要があります。
設定ファイルは `!include` で他のファイルを参照するため、必要なファイルを含む設定ディレクトリ全体を保持します。
マップのS3アーカイブについては、展開後のルートに `map/` と `config/` があるZIP形式に対応します。

元の `common.cfg` では `random.seed` を指定しています。
実験ごとのシードは、実行専用にコピーした設定へ反映し、すべての関連コンポーネントが同じ値を読むように上書きします。
シードは実験YAMLの `spec.conditions.seeds` に指定します。起動引数で指定する必要はありません。

## 起動・終了とリソース

ランチャーはカーネルの接続待ちとシミュレーターの起動を行い、準備後に `Start your agents` を出力します。
エージェントはこの準備が終わった後に接続させます。
シミュレーター内のコンポーネントは `localhost` を使うため、同一のシミュレーターコンテナで起動します。
エージェントは同じPodの別コンテナから `localhost:27931` へ接続します。

複数のJVMが起動するため、コンテナのメモリ設定と各JVMのヒープ設定を区別します。
既定の最大ヒープの合計は、GUI・イベント記録を除いて6120MiBです。実験サンプルではシミュレーターのメモリを8Giに設定しています。
ログディレクトリは `rcrs` ユーザーから書き込める必要があります。

本実行ではカーネル終了を待ってランチャーが終了します。事前計算ではエージェントの正常終了と生成データを確認し、ランチャーのプロセスグループを停止します。生成データをS3へ保存した後、別の本実行Podでサーバーを起動します。
成功判定、タイムアウト時の停止、スコア抽出、S3への結果保存はワーカーが行います。

## サーバーの最大ヒープ

`spec.simulator.java.maxHeapPercentage` を省略すると、ワーカーは `--memory` を渡さず、イメージの設定をそのまま使います。指定すると、コンテナのメモリ上限に対する割合（1〜100 の整数）を本実行の6個の子 JVM に配分します。エージェント側の設定とは独立しています。

```yaml
spec:
  simulator:
    image: ghcr.io/shima004/rcrs-server:v1.0.4
    resources: {cpu: 2, memory: 8Gi}
    java:
      maxHeapPercentage: 90
```

標準サーバー v1.0.4 の既定値を重みとして使い、各プロセスで MiB 未満を切り捨てます。1 MiB 未満の配分があれば検証時にエラーになります。

| プロセス | 既定値（MiB） | 8Gi の 90%（MiB） |
| --- | ---: | ---: |
| kernel | 2048 | 2467 |
| misc | 512 | 616 |
| traffic | 1024 | 1233 |
| collapse | 512 | 616 |
| clear | 512 | 616 |
| civilian | 1512 | 1821 |
| 合計 | 6120 | 7369 |

事前計算は Kernel だけを起動し、本実行と同じ配分を使います。上の例では `--memory kernel=2467m` を渡します。本実行は残り5個の `--memory` も追加します。起動ログで渡した値を確認できます。指定した割合は実行計画と実行 ID に反映され、再現時にも使われます。

ランチャー自体のヒープと各 JVM の `-Xms` は変更しません。**90% でも OOMKilled になる可能性があります。** ランチャーや各 JVM のヒープ外メモリなどの余裕を確保してください。カスタムイメージで割合を指定するには、標準と同じプロセス名と `--memory` オプションに対応したランチャーが必要です。

## 改造したシミュレーターを使う

[カスタムシミュレーターの作成ガイド](../templates/simulators/README.md) に、ビルド済みサーバーの配置、CLIの起動契約、イメージのビルド・登録、実験YAMLでの指定と動作確認をまとめています。自分でスコア関数やシミュレーション処理を変更したRCRSサーバーを使う場合に参照してください。

## 確認元

- [Dockerfile](https://github.com/shima004/rcrs-server/blob/7475b52ff49178f5f29c7c8b8e126bc1c5b3b395/Dockerfile)
- [起動引数](https://github.com/shima004/rcrs-server/blob/7475b52ff49178f5f29c7c8b8e126bc1c5b3b395/modules/launcher/src/rcrs/server/launcher/LauncherOptions.java)
- [起動・終了処理](https://github.com/shima004/rcrs-server/blob/7475b52ff49178f5f29c7c8b8e126bc1c5b3b395/modules/launcher/src/rcrs/server/launcher/RCRSLauncher.java)
- [各プロセスのヒープ設定](https://github.com/shima004/rcrs-server/blob/7475b52ff49178f5f29c7c8b8e126bc1c5b3b395/modules/launcher/src/rcrs/server/launcher/ProcessSpec.java)
- [共通設定とシード](https://github.com/shima004/rcrs-server/blob/7475b52ff49178f5f29c7c8b8e126bc1c5b3b395/maps/test/config/common.cfg)

[ドキュメント一覧へ](README.md)
