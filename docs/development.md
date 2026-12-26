# 開発ガイド

コマンドはリポジトリのルートで実行します。配布版の導入は [インストール](installation.md) を参照してください。

## ソースから実行・ビルドする

Go 1.24以降が必要です。CLIのCIではGo 1.26を使用します。[HelmのCI](../.github/workflows/helm.yml) は `go.mod` の指定に従います。

```sh
go run ./cmd/simworkflow --version
go run ./cmd/simworkflow experiment validate -f examples/experiments/module-comparison.yaml
go build -o bin/simworkflow ./cmd/simworkflow
./bin/simworkflow --version
```

Windowsの出力名は `bin/simworkflow.exe` です。開発ビルドは `dev` と表示されます。各ガイドの `simworkflow` は `go run ./cmd/simworkflow` に置き換えられます。

## 検証する

```sh
go test -race ./...
go vet ./...
go mod verify
python3 -m unittest discover -s scripts -p 'test_*.py'
```

テストにはローカルHTTPサーバーを使用するものがあります。実サービスの認証情報は不要です。ワーカーはLinuxコンテナ向けで、macOS・Windows向け配布物はクライアント機能を対象にしています。

Release用の全アーカイブをローカルで作る場合は、GoとPython 3を用意します。出力先は空のディレクトリを指定してください。

```sh
python3 scripts/build-release.py --version v0.1.0 \
  --helper-image "registry.example.com/simworkflow/worker@sha256:実際の64桁のdigest" \
  --output /tmp/simworkflow-release-v0.1.0
```

`--helper-image` には検証済みのdigest参照を指定します。省略時はソース内の既定値を使います。

OSストアへの実際の保存・取得・削除は明示的に選んだときだけ検証できます。仮の一時エントリを作成し、テスト後に削除します。OSストアが利用できる対話環境で実行してください。

```sh
SIMWORKFLOW_TEST_OS_KEYRING=1 go test ./internal/credentials -run TestSystemStoreRoundTrip -v
```

通常のテストではOSストアを使いません。自己更新は一時ディレクトリのバイナリで [go-selfupdate](https://github.com/creativeprojects/go-selfupdate) の動作を確認します。

再現用ZIPはローカルのS3・OCIレジストリ間で復元を検証します。公開イメージの取得も試す場合は `SIMWORKFLOW_TEST_PUBLIC_IMAGE` にdigest参照を指定します。

## 実装の構成

| パス | 担当 |
| --- | --- |
| `cmd/simworkflow/` | 設定・実験・マップのCLI、TUI、ダウンロード、ワーカーの入口 |
| `internal/cliupdate/` | 公開Releaseの選択・SHA-256検証・自己更新・起動確認 |
| `internal/agentbuild/` | Dockerビルド・単一イメージの登録、レジストリ認証・digest検証 |
| `internal/imageio/` | Dockerを使わないlinux/amd64イメージの解決・転送、接続先別の認証 |
| `internal/reproduction/` | 入力の固定、再現用ZIPの保存・検査・復元 |
| `internal/credentials/` | エンドポイント別のOS資格情報ストア、認証情報の解決 |
| `internal/config/` | 環境変数・共通YAML・.envの重ね合わせと検証 |
| `internal/connections/` | 認証付きのサービス接続確認 |
| `internal/experiment/` | 実験YAMLの検証、組み合わせ・マップ・シードの展開 |
| `internal/moduleconfig/` | Java／Pythonのモジュール設定生成 |
| `internal/maparchive/`・`internal/mapcatalog/` | マップの検査・登録・バージョン解決 |
| `internal/workflow/`・`internal/argo/` | Workflow生成・送信・状態参照 |
| `internal/worker/` | マップ準備、事前計算、本実行、結果収集 |
| `internal/storage/`・`internal/artifacts/` | S3保存・転送、結果の選択・取得 |
| `internal/operation/` | 送信準備と転送の進捗通知 |
| `internal/resultarchive/` | 結果アーカイブの読み取り |
| `charts/simworkflow/`・`ops/ansible/` | 実行基盤のチャート・K3s導入用playbook |
| `templates/simulators/` | カスタムシミュレーターのコンテナテンプレート |
| `templates/agents/` | Java・Pythonエージェントのコンテナテンプレート |
| `examples/experiments/` | 実験定義のサンプル |

## ドキュメントを更新する

[README](../README.md) は導入、[ガイド一覧](README.md) は目的別の案内、仕様は [接続設定](configuration.md) と [実験YAML](experiment-yaml.md) にまとめます。

公開例には架空の接続先を使います。実環境の記録はGit・Docker対象外の `examples/validation/`・`docs/validation.md` に置き、公開文書やテストから参照しません。追跡するとCIが公開を停止します。

実験例を変更したら、リポジトリのルートで全件の展開結果を [サンプル一覧](experiment-yaml.md#サンプルを選ぶ) と照合します。[設定生成例](adf-module-settings.md#ローカルで設定ファイルを生成する) も新しい出力先で確認します。

```sh
for file in examples/experiments/*.yaml; do
  ./bin/simworkflow experiment validate -f "$file" || break
  ./bin/simworkflow experiment plan -f "$file" || break
done
```

[インストール手順](installation.md) は配布物へ単独でコピーされるため、他ページへは絶対URLでリンクします。インフラの変更時は [チャートの検証](../charts/simworkflow/README.md#検証パッケージ化) と [Ansibleの構文確認](../ops/ansible/README.md#構文を確認する) も行います。

## CLIをリリースする

[release.yml](../.github/workflows/release.yml) は `v*` タグのpushでテスト・vet・依存検査を実行します。同じコミットのhelperを公開し、匿名取得と起動を確認後、digest・タグ・コミットをCLIに埋め込みます。

対象はLinux・macOS・Windowsのamd64／arm64です。CGOは無効、バイナリは未署名です。アーカイブにはCLI、`INSTALL.md`、存在すればLICENSEを同梱し、SHA-256一覧を `checksums.txt` として添付します。

新しいバージョンのタグを、リリースするコミットに作成してpushします。以下は `v0.1.0` の例です。既存のタグは再作成せず、pushだけを行います。

```sh
git push origin main
git tag -a v0.1.0 -m "SimWorkflow v0.1.0"
git push origin v0.1.0
```

`v0.*` と `-rc.1` などの接尾辞付きタグはプレリリースです。公開前のドラフトは同じタグのActionsで再試行できます。公開後の修正には新しいタグを使います。

ローカルで配布物を作る手順は [検証する](#検証する) を参照してください。

## helperを継続公開する

[helper-image.yml](../.github/workflows/helper-image.yml) は次の処理を行います。

- 対象パスのPull requestでは [cli-check.yml](../.github/workflows/cli-check.yml) が直接Goのraceテスト・vet・依存整合性検査を実行
- main更新：上記検査後、GHCRへ `latest` と `sha-<コミットSHA>` を公開
- `v*` タグ：release.ymlから呼び出し、上記検査後、同名タグと `sha-<コミットSHA>` を公開
- 手動実行：指定したrefのコミット固定タグを公開（mainならlatestも更新）

公開にはActionsの `GITHUB_TOKEN` と `packages: write` を使います。Dockerfileは `cmd/` と `internal/` のソースをコピーし、`.env`・マップ・ログを除外します。

GHCRでは初回登録後、リポジトリとは別にパッケージの **Change visibility → Public** を設定し、匿名でpullできることを確認してください。

参考：[GitHub公式のGHCR公開手順](https://docs.github.com/en/actions/tutorials/publish-packages/publish-docker-images)、[Container registryの公開範囲](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)。

[ドキュメント一覧へ](README.md)
