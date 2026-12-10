# K3s で Kubernetes クラスタを用意する

手元の管理端末から Ansible を実行し、既存の Linux ノードに SimWorkflow の実行基盤となる Kubernetes クラスタを作ります。K3s server 1 台で始められます。実験用のリソースを増やす場合は agent を追加できます。server も既定で Pod を実行します。この構成では server が停止すると Kubernetes API を利用できなくなります。

## 1. 前提条件を確認する

- 対象は systemd が動く Linux ノードです。各ノードに Ansible が対応する Python 3、sudo、固有のホスト名を用意します。OS ごとの cgroups などの要件と最小リソースは [K3s の要件](https://docs.k3s.io/installation/requirements) を確認してください。
- 管理端末に [Ansible](https://docs.ansible.com/projects/ansible/latest/installation_guide/intro_installation.html) を入れ、このリポジトリを取得します。playbook は `ansible-core` の組み込みモジュールで動きます。管理端末から各ノードへ SSH 接続し、sudo で root 権限を取得できることを確認してください。
- 各ノードから K3s インストーラー（`get.k3s.io`）、K3s リリースの配布先、必要なコンテナイメージのレジストリへ到達できるようにします。バージョンを指定しない場合は stable チャネルにもアクセスします。
- SimWorkflow Helm チャートは Kubernetes 1.28 以降と Helm 3.19 以降を前提とし、実験ノードには `linux/amd64` が必要です。K3s 本体に加え、チャートのサービスと実験 Pod の CPU・メモリ・ディスク容量を確保してください。[チャートの前提条件](../charts/simworkflow/README.md#前提)と[最初の実験のリソース例](quickstart.md#3-実験yamlを用意する)を参照してください。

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
ansible -i inventory.ini k3s_nodes -b -m ansible.builtin.ping
ansible-playbook -i inventory.ini ops/ansible/k3s-cluster.yml
```

[導入 playbook](../ops/ansible/k3s-cluster.yml) は server の API とノードが準備できてから、server 上のトークンで agent を参加させ、各 agent が Ready になるのを待ちます。server の初回導入では stable チャネルを使います。バージョンを固定する場合は `-e k3s_version=リリースタグ` を追加し、`v` から始まる K3s の正式なタグを指定します。新規 agent はインストール済み server と同じバージョンを使います。

agent を後から追加する場合はインベントリに追記し、server を含めて再実行します。再実行時は既存のサービスを再利用します。K3s のアップグレードや既存ノードの名前・API 接続先の変更は個別に管理してください。server のみの構成では、Ansible が `k3s_agents` に一致するホストがないという警告を表示し、agent の処理をスキップすることがあります。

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

同じ端末で `KUBECONFIG` を設定した状態で、[SimWorkflow Helm チャートの前提条件](../charts/simworkflow/README.md#前提)、[Secret の作成](../charts/simworkflow/README.md#認証情報を用意する)、[チャートのインストール](../charts/simworkflow/README.md#一式をインストールする)へ進みます。K3s 既定の Traefik を使う場合は、チャートの ingress-nginx 向け設定例を環境に合わせて調整してください。

HTTP レジストリを使う構成では、チャートの[インストール手順](../charts/simworkflow/README.md#一式をインストールする)にある [HTTP レジストリ用 playbook](../ops/ansible/k3s-http-registry.yml) を同じインベントリで実行できます。イメージ参照と同じホスト名・ポートを `registry_host` に指定します。設定を変更したノードでは K3s が再起動します。

チャートを導入して CLI の接続を設定したら、[最初の実験](quickstart.md)で動作を確認します。
