# K3s で Kubernetes クラスタを用意する

AnsibleでLinuxノードにK3sを導入します。serverは1台で、実験Podも実行します。容量はagentの追加で増やせます。server停止中はKubernetes APIを利用できません。

## 1. 前提条件を確認する

- 対象は systemd が動く Linux ノードです。各ノードに Ansible が対応する Python 3、sudo、固有のホスト名を用意します。OS ごとの cgroups などの要件と最小リソースは [K3s の要件](https://docs.k3s.io/installation/requirements) を確認してください。
- 管理端末に [Ansible](https://docs.ansible.com/projects/ansible/latest/installation_guide/intro_installation.html) を入れ、このリポジトリを取得します。playbook は `ansible-core` の組み込みモジュールで動きます。管理端末から各ノードへ SSH 接続し、sudo で root 権限を取得できることを確認してください。
- 各ノードから K3s インストーラー（`get.k3s.io`）、K3s リリースの配布先、必要なコンテナイメージのレジストリへ到達できるようにします。バージョンを指定しない場合は stable チャネルにもアクセスします。
- 実験ノードは `linux/amd64` です。[チャートの前提条件](../charts/simworkflow/README.md#前提) と [実験Podの要求量](quickstart.md#3-実験yamlを用意する) を確認します。

| 通信元 | 宛先 | ポート・用途 |
| --- | --- | --- |
| 管理端末 | 全ノード | TCP 22（SSH の既定ポート） |
| agent とクラスタ外の管理端末 | server | TCP 6443（Kubernetes API と agent の参加） |
| 全ノード | ノード間 | UDP 8472（既定の Flannel VXLAN）、TCP 10250（Metrics Server を使う場合） |

UDP 8472 はクラスタのノード間に限定してください。API へのアクセスも agent と管理端末など必要な通信元に絞ります。

## 2. インベントリを作る

次の例をリポジトリのルートに `inventory.ini` として保存し、名前・IP アドレス・SSH ユーザーを置き換えます。server だけで始める場合は `[k3s_agents]` セクションと `[k3s_nodes:children]` 内の `k3s_agents` 行を削除します。

```ini
[k3s_server]
k3s-server-01 ansible_host=192.168.10.10

[k3s_agents]
k3s-agent-01 ansible_host=192.168.10.11
k3s-agent-02 ansible_host=192.168.10.12

[k3s_nodes:children]
k3s_server
k3s_agents

[k3s_nodes:vars]
ansible_user=cluster-admin
```

- agent と管理端末は、既定では server の `ansible_host` を API の接続先に使います。SSH と API の接続先が異なる場合は、server の行に `k3s_api_host=k3s.lab.example` のように、両者から到達できる API 用 DNS 名または IPv4 アドレスを指定します。playbook は server の初回導入時にこのアドレスを API 証明書の SAN に追加します。
- Kubernetes 上のノード名は小文字化したインベントリ名です。別の名前を使う場合は、各ホストに有効で一意な Kubernetes ノード名を `k3s_node_name` で指定します。

## 3. Ansible で導入する

リポジトリのルートで、対象ホスト、SSH と sudo の疎通を確認してから playbook を実行します。sudo のパスワードが必要な場合、疎通確認と playbook の両方に `-K` を追加します。

```sh
ansible-inventory -i inventory.ini --graph
ansible-playbook -i inventory.ini ops/ansible/k3s-cluster.yml --syntax-check
ansible -i inventory.ini k3s_nodes -b -m ansible.builtin.ping
ansible-playbook -i inventory.ini ops/ansible/k3s-cluster.yml
```

[playbook](../ops/ansible/k3s-cluster.yml) はserverの準備後にagentを参加させ、各ノードがReadyになるまで待ちます。新規serverは既定でstableを使います。固定するには `-e k3s_version=リリースタグ` に `v` で始まる正式タグを指定します。新規agentはserverと同じバージョンです。

agent追加時はインベントリに追記し、serverを含めて再実行します。既存サービスは再利用されるため、更新やノード名・API接続先の変更は別途行います。serverのみの場合はagent対象なしの警告が出ることがあります。

## 4. ノードが Ready か確認する

server に SSH で接続し、次を実行します。server と登録したすべての agent が表示され、`STATUS` が `Ready` であることを確認します。

```sh
sudo k3s kubectl get nodes -o wide
```

起動や参加に失敗した場合は、該当ノードで `sudo journalctl -u k3s -n 100 --no-pager`（server）または `sudo journalctl -u k3s-agent -n 100 --no-pager`（agent）を確認します。

## 5. クラスタ外から kubectl と Helm を使う

管理端末に `kubectl` と Helm を用意します。次は sudo がパスワード不要な環境で、server の kubeconfig を専用ファイルへコピーする例です。SSH の接続先はインベントリの値に合わせてください。

```sh
mkdir -p "$HOME/.kube"
(
  umask 077
  kubeconfig_tmp=$(mktemp "$HOME/.kube/simworkflow-k3s.XXXXXX") || exit 1
  trap 'rm -f "$kubeconfig_tmp"' EXIT
  ssh cluster-admin@192.168.10.10 'sudo -n cat /etc/rancher/k3s/k3s.yaml' > "$kubeconfig_tmp" &&
    mv "$kubeconfig_tmp" "$HOME/.kube/simworkflow-k3s.yaml"
)
```

sudo が対話を必要とする環境では、管理者権限で同じファイルを読み出し、安全な経路でコピーしてください。管理端末でコピーしたファイルを開き、`clusters` 内の `server: https://127.0.0.1:6443` を `server: https://192.168.10.10:6443` のように変更します。 `k3s_api_host` を指定した場合はその値を使います。

```sh
export KUBECONFIG="$HOME/.kube/simworkflow-k3s.yaml"
kubectl get nodes -o wide
```

この kubeconfig にはクラスタ管理者の認証情報が含まれます。共有・コミットを避け、K3s 側で証明書が更新されたらコピーを取り直して接続先を設定し直します。[K3s のクラスタ外アクセス手順](https://docs.k3s.io/cluster-access)を参照してください。

## 6. SimWorkflow の実行基盤を導入する

`KUBECONFIG` を設定した端末で [Helmチャート](../charts/simworkflow/README.md#前提) を導入し、[最初の実験](quickstart.md) で確認します。K3s既定のTraefikを使う場合は、ingress-nginx向けの設定例を調整します。

HTTPレジストリには同じインベントリを使えます。変更したノードでK3sが再起動するため、[適用前の注意](../ops/ansible/README.md#httpレジストリの注意点) を確認してください。
