# K3s クラスタのセットアップ

前提条件、インベントリ、導入からReady確認、kubeconfigの取得までは [K3s導入ガイド](../../docs/k3s-cluster.md) を参照してください。

- [k3s-cluster.yml](k3s-cluster.yml) は systemd を使う Linux に K3s server 1 台と任意の台数の agent を導入します。導入対象を `k3s_server`・`k3s_agents` に分け、`k3s_nodes` にまとめます。
- [k3s-http-registry.yml](k3s-http-registry.yml) は導入済みの `k3s_nodes` に HTTP レジストリの接続設定を追加します。実行例は [Helm チャートのインストール手順](../../charts/simworkflow/README.md#一式をインストールする)を参照してください。

## 構文を確認する

[インベントリ例](../../docs/k3s-cluster.md#2-インベントリを作る) を `inventory.ini` に保存し、リポジトリのルートで実行します。

```sh
ansible-inventory -i inventory.ini --graph
ansible-playbook -i inventory.ini ops/ansible/k3s-cluster.yml --syntax-check
ansible-playbook -i inventory.ini ops/ansible/k3s-http-registry.yml --syntax-check
```

導入用playbookの `--check` ではインストール・参加・Ready確認をスキップします。agent追加時もserverを対象に含めます。

## HTTPレジストリの注意点

`registry_host` はスキームやパスを除いたホスト名とポートです。HTTPでは通信を暗号化できません。信頼できる隔離環境に限定し、通常はHTTPSを使用してください。

稼働中の `k3s` または `k3s-agent` が1つあるノードを1台ずつ処理します。`/etc/rancher/k3s/registries.yaml` に未登録のエンドポイントを先頭に追加し、変更時だけサービスを再起動します。既存ファイルのバックアップにも認証情報が含まれる場合があります。

server再起動中はAPIが一時停止します。作業後は [Ready](../../docs/k3s-cluster.md#4-ノードが-ready-か確認する) と [イメージ取得](../../docs/quickstart.md) を確認します。
