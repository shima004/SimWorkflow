# Pythonエージェントのコンテナテンプレート

Java連携を使わないADF互換エージェント向けです。ソースは [rescue-python](https://github.com/shima004/rescue-python)（uv）または [adf-sample-agent-python](https://github.com/adf-python/adf-sample-agent-python)（pip）などを用意します。両方式とも [ビルド・登録](../../../docs/agent-build.md) 後に表示されるdigest付きの `image:` を実験YAMLに指定します。

| 方式 | 対象 | Dockerfile |
| --- | --- | --- |
| [uv](#uvを使う場合) | Python 3.14・rescue-python基準 | `Dockerfile.uv` |
| [pip](#pipを使う場合) | Python 3.13・従来サンプル向け | `Dockerfile` |

## uvを使う場合

`Dockerfile.uv` は `ghcr.io/astral-sh/uv:0.13.5-python3.14-trixie-slim` で `uv sync --locked` を実行し、仮想環境を `python:3.14-slim-trixie` にコピーします。

使用できるイメージとタグは [公式のDocker連携手順](https://docs.astral.sh/uv/guides/integration/docker/) を参照してください。

1. `Dockerfile.uv` と `.dockerignore` をエージェントリポジトリのルートへコピーします。
2. 新規プロジェクトでは `pyproject.uv.toml` を `pyproject.toml` という名前でコピーします。既存の `pyproject.toml`・`uv.lock` がある場合はそれらを使います。Python 3.14に対応していることを確認し、独自依存も保持してください。
3. 比較したいモジュールを `src` 以下に追加します。
4. 以下のコマンドでロックファイルを生成し、イメージをビルド・登録します。

```sh
uv lock --python 3.14
simworkflow agent build --dockerfile Dockerfile.uv \
  --repository my-team/agent-python --tag v1 --push .
```

`uv lock` はPythonや依存の取得にネットワークを使う場合があります。`uv.lock` と `pyproject.toml` は一緒に管理します。既存ロックは `uv lock --check --python 3.14` で整合性を確認できます。

テンプレートの `pyproject.uv.toml` は、ADF Core v0.2.18と `rcrscore` v0.2.3をコミットで固定しています。
Gitソースはエージェント側の `[tool.uv.sources]` に明示します。依存パッケージ自身のGitソース設定に頼らない形です。
独自の追加依存も `pyproject.toml` で管理します。このDockerfileでは `requirements.txt` はインストールに使いません。

```sh
# 既存のrequirements.txtの依存を取り込む場合
uv add -r requirements.txt

# 新たな依存を追加する場合（numpyは例）
uv add numpy
```

取り込み後は `[tool.uv.sources]` の参照先を確認してください。ADF Coreを変更した場合は、そのバージョンに対応する `rcrscore` も指定します。
ローカルで試す場合は先にシミュレーターを起動します。

```sh
uv run --locked python main.py --host localhost --port 27931
```

ホストの `.venv` は `.dockerignore` で除外します。コンテナではビルド時に作成した `/app/.venv/bin/python` を使います。

詳細は [uvの依存管理](https://docs.astral.sh/uv/concepts/projects/dependencies/) を参照してください。

uvテンプレートの標準レイアウトは次のとおりです。追加のデータディレクトリが必要な場合は `Dockerfile.uv` の実行ステージに `COPY` を追加してください。起動時に使う `python` は `/app/.venv/bin/python` です。

```text
agent/
├── Dockerfile.uv
├── .dockerignore
├── pyproject.toml
├── uv.lock
├── main.py
├── config/
│   ├── launcher.yaml
│   └── module.yaml
└── src/
```

出典ラベルを設定したい場合は `docker build` を直接使い、 `--build-arg AGENT_SOURCE=https://github.com/OWNER/AGENT --build-arg AGENT_REVISION=COMMIT` を追加します。

## pipを使う場合

1. このディレクトリの `Dockerfile` と `.dockerignore` を、エージェントリポジトリの `main.py` があるディレクトリへコピーします。
2. 比較したいモジュールのPythonソースを `src` 以下に追加します。必要な依存ライブラリを `requirements.txt` に追加します。
3. 同じディレクトリで次のコマンドを実行します。

```sh
simworkflow agent build --repository my-team/agent-python --tag v1 --push .
```

ビルド時にGitリポジトリとPythonパッケージを取得するため、ネットワーク接続が必要です。

ADF Coreの `uv.sources` で指定されている `rcrscore` は、pip用に先にGitからインストールします。
テンプレートの `RCRS_CORE_REF` は `v0.2.3` です。使用するADF Coreの依存設定に合わせて変更できます。

```sh
docker build --build-arg RCRS_CORE_REF=v0.2.3 \
  -t registry.example.com/my-team/agent-python:v1 .
```

元のサンプルの `requirements.txt` はADF CoreのGitリポジトリを参照します。
実験を再現する際には、その参照をコミットに固定し、その他の依存バージョンとイメージのダイジェストも固定してください。

## コンテナの取り決め

| 項目 | パス・内容 |
| --- | --- |
| 作業ディレクトリ | `/app` |
| 元のモジュール設定 | `/app/config/module.yaml` |
| 起動設定 | `/app/config/launcher.yaml` |
| 起動処理 | `python main.py` |
| ワーカーが生成する実験用設定 | `/work/modules/<role>/module.yaml` |
| シミュレーター接続先の引数 | `--host localhost --port 27931` |

[ワーカー](../../../internal/worker/agent.go) は種類別に設定を生成し、`launcher.yaml` の `adf.agent.moduleconfig.filename`、チーム名、事前計算ディレクトリを書き換えます。実行ユーザーに書き込み権限が必要です。事前計算では `main.py` に `--precompute` を渡します。

`matrix` の候補をすべてインポートできるイメージなら、構成ごとの再ビルドは不要です。[実行手順](../../../docs/execution.md) も参照してください。

uv版は既存・新規ロックでビルド、ヘルプ起動、モジュールのインポートを確認済みです。統一後のArgo実行とpip版のビルドは未検証です。
