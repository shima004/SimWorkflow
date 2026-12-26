# SimWorkflow CLIのインストール

[GitHub Releases](https://github.com/shima004/SimWorkflow/releases) から利用するOSとCPUに合うアーカイブと `checksums.txt` をダウンロードします。GoやDockerはCLIの起動には不要です。`agent build` を使用する場合はDocker CLI・BuildxとDockerデーモンが必要です。詳しくは [ビルド・登録ガイド](https://github.com/shima004/SimWorkflow/blob/main/docs/agent-build.md) を参照してください。実験ワーカーはLinuxコンテナ上で動作し、Windows・macOSではクライアントコマンドを利用します。

この手順は配布アーカイブの `INSTALL.md` にも同梱されます。リポジトリが手元にあれば、接続設定の前に [サンプルで実行計画を確認](https://github.com/shima004/SimWorkflow/blob/main/docs/experiment-yaml.md#サンプルを選ぶ) できます。

## 配布物の選択

| OS | 配布ファイルのOS表記 | 形式 |
| --- | --- | --- |
| Linux／WSL | linux | tar.gz |
| macOS | darwin | tar.gz |
| Windows | windows | zip |

CPUはIntel／AMDの64bitなら `amd64`、Apple SiliconなどのARM64なら `arm64` を選びます。

## チェックサムの確認

Linuxでは `sha256sum ダウンロードしたファイル`、macOSでは `shasum -a 256 ダウンロードしたファイル`、WindowsのPowerShellでは `Get-FileHash ダウンロードしたファイル -Algorithm SHA256` を実行し、`checksums.txt` の該当行と一致することを確認してください。

## PATHへの配置

Linux／macOSの例（バージョン・OS・CPUは選択したファイルに合わせて変更）：

```sh
tar -xzf simworkflow_v0.1.0_linux_amd64.tar.gz
mkdir -p "$HOME/.local/bin"
install -m 755 simworkflow "$HOME/.local/bin/simworkflow"
export PATH="$HOME/.local/bin:$PATH"
simworkflow --version
```

PATHの設定は利用するシェルの設定ファイルにも追加してください。WindowsではZIPを展開し、`simworkflow.exe` を配置したフォルダーをユーザーのPATHに追加して、新しいターミナルを開きます。

配布バイナリはコード署名・公証をしていません。OSの設定によって初回起動時に確認が必要になる場合があります。

## 接続設定

初回だけ接続設定を作成します。

```sh
simworkflow config init
simworkflow config path
# 表示されたconfig.yamlに接続先・名前空間・バケット名を入力
simworkflow credentials set s3
# Argo・レジストリに認証が必要なら、それぞれ登録
simworkflow config check
```

認証情報はOSの資格情報ストアへ保存します。Argoには `simworkflow credentials set argo`、レジストリには `simworkflow credentials set registry` を使います。トークン認証なら後者に `--auth token` を付けます。Linux／WSLやCIの要件は [認証情報ガイド](https://github.com/shima004/SimWorkflow/blob/main/docs/credentials.md) を参照してください。

## 更新

自己更新対応の配布バイナリでは、次のコマンドを使えます。

```sh
# 更新候補だけを確認する（ファイルは変更しない）
simworkflow self-update --check --prerelease

# v0.xなどのプレリリースを含めて更新する
simworkflow self-update --prerelease

# 特定の新しいバージョンへ更新する
simworkflow self-update --version v0.1.2

simworkflow --version
```

既定では正式リリースを探します。`v0.x` を含めるには `--prerelease`、新しいバージョンを直接指定するには `--version` に公開済みタグを渡します。

新しいCLIのSHA-256と起動を確認してから置き換えます。復旧が必要なら表示されたバックアップの案内に従います。

インストール先の書き込み権限が必要です。接続設定と認証情報は引き継がれます。

自己更新に対応していない旧CLIは、初回のみ手動で更新してください。

既定のhelperも更新されます。設定による上書きと送信済み実験には影響しません。

## 更新できない場合

| 症状 | 対処 |
| --- | --- |
| 更新候補が見つからない | プレリリースを使う場合は `--prerelease` を付ける。ネットワークからGitHub Releasesへ接続できるか確認する |
| インストール先へ書き込めない | 自分が書き込めるディレクトリへ配置するか、手動でアーカイブを展開して置き換える |
| 更新のロックが残っている | 更新プロセスが動いていないことを確認し、実行ファイル名に `.update.lock` を付けたファイルを取り除く |
| Windowsで実行ファイルを置き換えられない | WSL共有フォルダーなどのUNCパスを避け、ローカルドライブへ配置する。更新後、削除できなかった旧ファイルが隠しファイルとして残る場合がある |
| バージョンが `dev` で更新を拒否される | 開発ビルドは確認のみ対応。[GitHub Releases](https://github.com/shima004/SimWorkflow/releases) の配布バイナリを手動で導入する |

インストール後は [接続設定](https://github.com/shima004/SimWorkflow/blob/main/docs/configuration.md) → [最初の実験](https://github.com/shima004/SimWorkflow/blob/main/docs/quickstart.md) の順に進めてください。
