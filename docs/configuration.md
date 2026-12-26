# 接続設定

接続先・名前空間・バケット名などはユーザーごとの `config.yaml` に指定します。認証情報は [OSの資格情報ストア](credentials.md) へ保存します。CIでは環境変数から渡すこともできます。

## 初期設定

管理者から次の情報を受け取ります。自分で用意する場合は [実行環境の準備](distribution.md) を参照してください。

| サービス | 必要な情報 |
| --- | --- |
| Argo | ServerのURL、名前空間、認証が必要ならトークン |
| S3 | エンドポイントURL、バケット名、リージョン、アクセスキーIDとシークレットキー |
| レジストリ | URL、認証が必要ならユーザー名・パスワードまたはトークン |

初回は `config init` で設定ファイルを作成します。設定済みの場合は `config path` から始めます。

```sh
simworkflow config init
simworkflow config path
# 表示されたconfig.yamlを編集して接続先・名前空間・バケット名を入力
simworkflow credentials set s3
# Argo・レジストリに認証が必要なら、それぞれ登録
simworkflow config check
```

`XDG_CONFIG_HOME` が設定されていれば、その下の `simworkflow/config.yaml` を使用します。絶対パスを指定してください。未設定時はOSのユーザー設定ディレクトリを使います。

| 環境 | 通常の保存先 |
| --- | --- |
| Linux／WSL | `~/.config/simworkflow/config.yaml` |
| macOS | `~/Library/Application Support/simworkflow/config.yaml` |
| Windows | `%AppData%\simworkflow\config.yaml` |

ファイルが存在しない場合、自動読み込みは省略します。環境変数だけでの運用もできます。

## YAMLの書式

[初期テンプレート](../internal/config/config.example.yaml) の接続先を編集します。

```yaml
credentials:
  store: keyring

argoWorkflow:
  server: https://argo.example.com
  namespace: argo-workflows

s3:
  endpoint: https://s3.example.com
  region: us-east-1
  bucket: simworkflows
  forcePathStyle: true

registry:
  url: https://ghcr.io

simScope:
  url: ""

workflow:
  helperImage: ""

httpTimeout: 30s
```

URL・名前空間・バケット名を利用環境に合わせて変更します。SimScopeを使う場合は `simScope.url` も指定します。

## コマンド別の接続要件

CLIが読み込む設定を示します。実際に通信するサービスは操作によって異なります。

| コマンド | 必要な接続設定 |
| --- | --- |
| `--version`、`config init`・`path`、`experiment validate`・`plan`・`modules`、`experiment reproduce --dry-run` | 不要 |
| `self-update` | 不要。更新確認にはGitHubへの接続が必要 |
| `experiment list` の一覧表示、`experiment stop` | Argo |
| `experiment delete`（一覧の `d` を含む） | Argo・S3 |
| `s3 usage` | S3 |
| `agent build` | レジストリ。`--push` がある場合だけ認証情報を読み込む |
| `config check`、`map` 全般、上記以外の `experiment` | Argo・S3・レジストリ |

一覧から操作を選ぶと、その操作の設定も読み込みます。`retry --dry-run` は元のWorkflowと保存済み計画を参照し、`render` はイメージを解決してS3へ書き込みます。

## 設定項目一覧

必須項目は利用するサービスごとに指定します。

| YAMLの項目 | 環境変数 | 必須 | 既定値・用途 |
| --- | --- | --- | --- |
| `credentials.store` | `CREDENTIALS_STORE` | 任意 | 新規テンプレートは `keyring`。省略時は互換性のため `environment` |
| `argoWorkflow.server` | `ARGO_WORKFLOW_SERVER` | 必須 | Argo ServerのURL |
| `argoWorkflow.namespace` | `ARGO_WORKFLOW_NAMESPACE` | 任意 | `argo`。操作する名前空間 |
| `argoWorkflow.token` | `ARGO_WORKFLOW_TOKEN` | 任意 | Bearerトークン。接頭辞なし。未設定は匿名 |
| `s3.endpoint` | `S3_ENDPOINT` | 必須 | S3互換サービスのURL |
| `s3.region` | `S3_REGION` | 任意 | `us-east-1` |
| `s3.bucket` | `S3_BUCKET` | 必須 | 保存先バケット名 |
| `s3.accessKeyID` | `S3_ACCESS_KEY_ID` | 必須 | アクセスキーID |
| `s3.secretAccessKey` | `S3_SECRET_ACCESS_KEY` | 必須 | シークレットアクセスキー |
| `s3.sessionToken` | `S3_SESSION_TOKEN` | 任意 | 一時認証情報のセッショントークン |
| `s3.forcePathStyle` | `S3_FORCE_PATH_STYLE` | 任意 | `true`。パス形式のバケットアクセス |
| `registry.url` | `REGISTRY_URL` | 必須 | イメージレジストリのURL |
| `registry.username` | `REGISTRY_USERNAME` | 任意 | パスワードと組み合わせて指定 |
| `registry.password` | `REGISTRY_PASSWORD` | 任意 | ユーザー名と組み合わせて指定 |
| `registry.token` | `REGISTRY_TOKEN` | 任意 | Bearerトークン。ユーザー名・パスワードと併用不可 |
| `simScope.url` | `SIMSCOPE_URL` | 任意 | 既定なし。SimScopeを利用する場合だけ指定 |
| `workflow.helperImage` | `SIMWORKFLOW_HELPER_IMAGE` | 任意 | 空文字。CLIに同梱された検証済みhelperのdigestを使用 |
| `httpTimeout` | `HTTP_TIMEOUT` | 任意 | `30s`。各HTTPリクエストの制限時間。正の期間 |

認証情報をYAMLに書けるのは `environment` 方式のみです。

接続先には `http://` または `https://` で始まるURLを指定し、ユーザー情報・クエリ・フラグメントは省きます。
レジストリの認証は匿名・ユーザー名とパスワード・トークンのいずれかを選択できます。
`ARGO_WORKFLOW_NAMESPACE` と `S3_REGION` に既定値を使う場合は、項目ごと省略してください。

## helperイメージを選ぶ

通常は指定不要です。優先順位は次の順です。

1. `experiment render`／`submit` の `--helper-image`
2. 環境変数 `SIMWORKFLOW_HELPER_IMAGE`（未指定なら作業ディレクトリの `.env`）
3. 共通YAMLの `workflow.helperImage`
4. CLIに埋め込まれた、そのリリースで検証済みのdigest

環境ごとに独自helperを使う場合は、共通設定へ指定します。

```yaml
workflow:
  helperImage: registry.example.com/simworkflow/worker:v1
```

```sh
# この送信だけ変更する
simworkflow experiment submit -f experiment.yaml \
  --helper-image registry.example.com/simworkflow/worker:v2
```

再現性を重視する場合はタグの代わりに `@sha256:...` で固定します。既定に戻すには設定値を空にして `--helper-image` を省略します。

[独自helperのビルド](distribution.md#独自helperをビルドする)・[リリース手順](development.md#cliをリリースする)

## 読み込み方式と優先順位

接続先などの通常設定は **環境変数 > `.env` > `config.yaml` > 既定値** の順です。値ごとに重ね合わせ、環境変数を明示的に空にした場合も優先します。YAMLの `""`・`false` も明示された値として扱います。

認証情報は `credentials.store` で扱いを選びます。

| 方式 | 認証情報の取得元 |
| --- | --- |
| `keyring` | サービス単位で環境変数を優先し、指定がなければOSストア。`.env`・YAMLの認証情報は使用しない |
| `environment` | 従来どおり環境変数 > `.env` > YAML。OSストアへはアクセスしない |

`keyring` で環境変数を使う場合は、サービスごとに認証情報を一組まとめて指定します。

## 別ファイルの指定

```sh
# 共通設定とは別のYAMLを使う
simworkflow --config /path/to/config.yaml experiment submit -f experiment.yaml

# 別の場所へテンプレートを作る
simworkflow --config ./config.local.yaml config init

# .envを読まず、環境変数と共通YAMLを使う
simworkflow --env-file='' experiment status WORKFLOW_NAME

# 設定ファイルを一切読まず、環境変数だけで使う
CREDENTIALS_STORE=environment simworkflow --config='' --env-file='' config check
```

`--config` と `--env-file` はコマンドの前に置きます。空文字でそれぞれの読み込みを無効にできます。

認証情報を含む設定ファイルはGitに追加しないでください。

## 作業ディレクトリごとに.envを使う

リポジトリの `.env.example` は `keyring` 方式です。次の例では作業ディレクトリにコピーして使います。

```sh
cp .env.example .env
chmod 600 .env
# 接続先・名前空間・バケット名を編集
simworkflow credentials set s3
simworkflow config check
```

`.env` には `KEY=value` または `export KEY=value` を1行ずつ書きます。引用符とコメントを使えます。変数やエスケープは展開されません。

平文の認証情報を含む既存の `.env` からは [OSストアへ移行](credentials.md#既存のenvyamlから移行する) できます。

## 接続確認

`config check` で設定と認証情報を確認します。サービスへの読み取りアクセスも確認するには `config check --connect` を使います。詳しくは [接続確認とトラブル対応](connections.md) を参照してください。

[ドキュメント一覧へ](README.md)
