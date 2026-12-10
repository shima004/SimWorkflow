# K3s クラスタのセットアップ

[K3s 導入ガイド](../../docs/k3s-cluster.md)に、Linux ノードの前提条件、インベントリ例、実行コマンド、Ready の確認、クラスタ外からの kubeconfig の利用手順があります。

- [k3s-cluster.yml](k3s-cluster.yml) は systemd を使う Linux に K3s server 1 台と任意の台数の agent を導入します。導入対象を `k3s_server`・`k3s_agents` に分け、`k3s_nodes` にまとめます。
- [k3s-http-registry.yml](k3s-http-registry.yml) は導入済みの `k3s_nodes` に HTTP レジストリの接続設定を追加します。実行例は [Helm チャートのインストール手順](../../charts/simworkflow/README.md#一式をインストールする)を参照してください。
