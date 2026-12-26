# 認証情報の管理

`config init` の既定設定では、接続先を `config.yaml`、認証情報をOSの資格情報ストアに保存します。

## 登録する

先に [接続設定](configuration.md) のURL、Argoの名前空間、S3のバケット名を設定してください。

```sh
simworkflow credentials set s3

# 認証が必要な場合だけ登録
simworkflow credentials set argo
simworkflow credentials set registry
# レジストリでBearerトークンを使う場合
simworkflow credentials set registry --auth token
```

画面の案内に従って入力します。入力中の値は非表示です。

| サービス | 登録する情報 |
| --- | --- |
| S3 | アクセスキーID、シークレットキー、必要に応じてセッショントークン |
| Argo | トークン |
| レジストリ | ユーザー名とパスワード、またはトークン |

認証情報を更新するには、同じ接続先で `credentials set` を再実行します。サービスごとに一組まとめて置き換わります。

どのサービスの認証情報を参照するかは [コマンド別の接続要件](configuration.md#コマンド別の接続要件) で確認できます。

既存の設定でOSの資格情報ストアを使う場合は、次の項目を指定します。

```yaml
credentials:
  store: keyring
```

## 確認・削除する

```sh
simworkflow credentials status
simworkflow credentials status s3
simworkflow config check
simworkflow config check --connect
```

`credentials status` はOSストアの登録状況、`config check` は設定全体、`--connect` は読み取りアクセスを確認します。

現在の接続先のS3認証情報を削除する場合は、次を実行します。

```sh
simworkflow credentials delete s3
```

認証情報を指定しない場合、Argoとレジストリには匿名で接続します。S3にはアクセスキーが必要です。

## 接続先ごとの分離

登録は以下の設定に紐づきます。

| サービス | 登録を区別する設定 |
| --- | --- |
| Argo | サーバーURL・名前空間 |
| S3 | エンドポイントURL・バケット名 |
| Registry | レジストリURL |

複数の環境を使う場合は、`--config FILE` で対象の環境を選んでから登録・削除します。

## OSごとの要件

| OS | 保存先・要件 |
| --- | --- |
| macOS | Keychain。OSの `/usr/bin/security` を使用 |
| Windows | Windows Credential Manager |
| Linux | D-BusのSecret Serviceと利用可能なloginコレクション（GNOME Keyringなど） |

OS側で資格情報ストアが利用できる必要があります。ロックされている場合はOSの操作で解除してください。OSストアの解除やアクセス許可を求められる場合があります。

WSLではLinuxのストアを使用し、WindowsのCredential Managerへ自動接続しません。Secret Serviceを用意するか、Windows向けCLIを使うか、以下の環境変数方式を選んでください。利用できないOSストアの代わりに、平文ファイルへ自動で保存・読み込みすることはありません。

1サービス分の登録データには2400バイトの上限があります。長い一時トークンなどで保存できない場合は、次の環境変数方式を使ってください。

## 環境変数とCI

keyring方式でも、認証用の環境変数が1つでも指定されたサービスは、環境変数だけで認証します。S3ならキーIDとシークレットキー、一時認証ならセッショントークンも一緒に指定します。OSストアの値を補完して組み合わせることはしません。明示的な空文字も上書きとして扱います。

CIやヘッドレス環境でOSストアへアクセスさせない場合は、`CREDENTIALS_STORE=environment` を設定します。必要な認証情報はCIのSecrets管理機能などからプロセス環境へ渡してください。

```yaml
# GitHub Actionsのジョブ／ステップ内の設定例
env:
  CREDENTIALS_STORE: environment
  ARGO_WORKFLOW_TOKEN: ${{ secrets.ARGO_WORKFLOW_TOKEN }}
  S3_ACCESS_KEY_ID: ${{ secrets.S3_ACCESS_KEY_ID }}
  S3_SECRET_ACCESS_KEY: ${{ secrets.S3_SECRET_ACCESS_KEY }}
```

接続先・名前空間・バケット名なども別途設定します。この例だけでは実験は実行できません。`environment` 方式は既存の `.env`・YAMLからの認証情報読み込みも許可する互換モードです。環境変数だけを使うなら `--config='' --env-file=''` でファイル読み込みも無効にできます。

## 既存の.env・YAMLから移行する

1. 共通YAMLで `credentials.store: keyring` を指定し、接続先などは維持します。
2. `credentials set` の非表示入力で必要な認証情報を登録します。
3. `credentials status` と `config check --connect` で確認します。認証用の環境変数を設定済みなら、それらがOSストアより優先される点に注意してください。
4. 確認後、`.env`・YAMLに残った認証情報を自分で削除します。

`.env` の `CREDENTIALS_STORE` はYAMLより優先されます。`environment` が残っていれば変更してください。

[ドキュメント一覧へ](README.md)
