# エージェントイメージのビルド・登録

`agent build` にはDocker CLI・Buildxと起動済みのDockerデーモンが必要です。

## 準備

エージェント本体を用意し、言語に合わせてテンプレートのファイルをコピーします。ビルドコンテキストはエージェントのリポジトリです。

| プロジェクト | テンプレート | 実験YAMLの `runtime` |
| --- | --- | --- |
| Gradleラッパーと `launch` タスクがある | [Java](../templates/agents/java/README.md) | `java` |
| Python 3.14と `uv.lock` を使う | [Python（uv）](../templates/agents/python/README.md#uvを使う場合) | `python` |
| Python 3.13と `requirements.txt` を使う | [Python（pip）](../templates/agents/python/README.md#pipを使う場合) | `python` |

[接続設定](configuration.md) の `registry.url` または環境変数 `REGISTRY_URL` に、レジストリのルートURLを指定します。

```yaml
registry:
  url: https://registry.example.com
```

登録に認証が必要なら [認証情報を設定](credentials.md) します。Argo・S3は不要です。

## ビルドして登録する

エージェントリポジトリで実行します。Pythonのuvテンプレートの例です。

```sh
simworkflow agent build \
  --dockerfile Dockerfile.uv \
  --repository my-team/agent-python \
  --tag v1 \
  --push .
```

この例では `registry.example.com/my-team/agent-python:v1` を作ります。`--repository` はレジストリ名を含めない相対パスです。登録済みのタグを指定すると、そのタグの参照先を更新します。

成功すると、登録後のダイジェストを検証して次のように表示します。

```text
Published registry.example.com/my-team/agent-python:v1

image: registry.example.com/my-team/agent-python@sha256:...
```

表示された `image:` を実験YAMLの `spec.agents[].image` に指定します。実行ノードからも、このレジストリへのアクセスが必要です。プライベートレジストリならクラスタ側のイメージ取得用認証も別途設定します。

`--push` を省略するとローカルでのビルドまでを行います。ベースイメージや依存パッケージの取得はDockerfileに従って行います。

```sh
simworkflow agent build --repository my-team/agent-python --tag v1 \
  --dockerfile Dockerfile.uv .
```

## オプション

| 指定 | 既定 | 内容 |
| --- | --- | --- |
| `--repository` | 必須 | レジストリ内のリポジトリパス |
| `--tag` | `latest` | イメージのタグ |
| `--dockerfile` | `CONTEXT/Dockerfile` | Dockerfileのパス。明示時は現在のディレクトリから解決 |
| `--platform` | `linux/amd64` | 単一の `os/architecture[/variant]` |
| `--push` | `false` | ビルド後に登録する |
| 最後の引数 | `.` | ローカルのビルドコンテキスト |

オプションはコンテキストの前に指定します。複数プラットフォームの同時ビルド、リモートGitコンテキスト、追加のDockerビルド引数は現時点では扱いません。必要な場合はDockerコマンドを直接使用してください。

## 認証と一時ディスク容量

`--push` ではCLIが直接アップロードします。登録先の認証は `credentials set registry` または環境変数、ベースイメージの取得はDocker側で設定します。

HTTPレジストリには `REGISTRY_URL=http://...` で登録でき、Dockerデーモンのinsecure-registry設定はアップロードに不要です。HTTPSを指定した場合は証明書を検証します。認証用トークンの取得先やアップロード先が別ホストへ転送されるレジストリには対応していません。

イメージ相当の一時領域が必要です。終了時に一時アーカイブを削除し、Dockerイメージは残します。`HTTP_TIMEOUT` はHTTPリクエストごとに適用されます。

イメージに含めるファイルはDockerfileと `.dockerignore` で管理します。

[最初の実験](quickstart.md)・[ドキュメント一覧](README.md)
