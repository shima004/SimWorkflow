# K3s クラスタのセットアップ

[k3s-cluster.yml](k3s-cluster.yml) は systemd を使う Linux ノードに、K3s server 1台と任意の台数の agent をセットアップします。Ansible から各ノードへ SSH 接続でき、sudo で root 権限を取得できることが前提です。ノードの要件と必要な通信は [K3s の要件](https://docs.k3s.io/installation/requirements) を参照してください。

`inventory.ini` の例です。ホスト名とアドレスは環境に合わせて変更してください。

```ini
[k3s_server]
k3s-server-01 ansible_host=192.168.10.10

[k3s_agents]
k3s-agent-01 ansible_host=192.168.10.11
k3s-agent-02 ansible_host=192.168.10.12

[k3s_nodes:children]
k3s_server
k3s_agents
```

```sh
ansible-playbook -i inventory.ini -u cluster-admin ops/ansible/k3s-cluster.yml
```

- agent は server の `ansible_host` の TCP 6443 に接続します。接続先が SSH 用アドレスと異なる場合は、server のインベントリ行に `k3s_api_host` を DNS 名または IPv4 アドレスで指定してください。
- server の初回インストール時に `-e 'k3s_version=<K3s のリリースタグ>'` でバージョンを固定できます。省略時はインストーラーの stable チャネルを使います。新規 agent はインストール済み server と同じバージョンを使います。
- Kubernetes のノード名には小文字化したインベントリ名を使います。必要に応じて各ホストに一意な `k3s_node_name` を指定してください。
- 再実行時は既存のサービスを再利用します。バージョン変更と既存クラスタの再構成は対象外です。server の kubeconfig は `/etc/rancher/k3s/k3s.yaml` にあります。

server 上で `sudo k3s kubectl get nodes -o wide` を実行すると参加状況を確認できます。HTTP レジストリを使う場合は、同じインベントリで [k3s-http-registry.yml](k3s-http-registry.yml) を実行できます。
