# SimWorkflow Helmチャート

クラスタに実行基盤を導入します。CLIは手元のPCで使います。

| コンポーネント | 既定の構成 |
| --- | --- |
| Argo Workflows | 公式Chart 2.0.16 / Argo v4.1.6、対象はリリースの名前空間 |
| PostgreSQL | 17.6、ノード状態のオフロードとWorkflowアーカイブを有効化 |
| S3 | RustFS 1.0.4、単一Pod・100Gi PVC、実験用バケットを作成 |
| レジストリ | Distribution 3.1.2、Basic認証・50Gi PVC |
| 実験の権限 | `simworkflow` ServiceAccountにexecutor権限 |
| CLIの権限 | `simworkflow-client` ServiceAccountに送信・参照・停止・削除の権限 |

SimScopeは任意の外部サービスとしてURLだけを設定します。シミュレーター・エージェントのイメージとマップは利用者が用意します。

新規クラスタには [K3s導入手順](../../docs/k3s-cluster.md) があります。[既存サービスを使う場合](#既存サービスへ切り替える) は導入するサービスのSecretだけを準備します。設定は [values.yaml](values.yaml) と [スキーマ](values.schema.json) を参照してください。

## 前提

- Kubernetes 1.28以降、Helm 3.19以降。実験ノードは `linux/amd64`。
- PVCを割り当てられるStorageClass、または事前作成済みのPVC。
- Argo CRDの導入権限。CRDは公式依存ChartのインストールJobで管理します。
- 外部公開する場合は、Ingress ControllerとTLS証明書、名前解決と到達経路。

1名前空間につき1つのArgo Controllerを使用します。既存Argoが管理する名前空間へ、新しいControllerを重ねてインストールしないでください。既存環境を使う構成は後述します。

## 認証情報を用意する

同じ名前空間に次のSecretを事前作成します。名前は `values.yaml` の `existingSecret` で変更できます。

| Secret | 必須キー | 用途 |
| --- | --- | --- |
| `simworkflow-s3-credentials` | `access-key`, `secret-key` | RustFSとバケット作成Job |
| `simworkflow-postgresql-credentials` | `username`, `password` | PostgreSQLとArgo |
| `simworkflow-registry-auth` | `htpasswd`, `http-secret` | bcrypt形式の認証ファイルとRegistry内部の署名キー |

パスワードマネージャーやExternal Secretsなどから供給できます。以下はBash・OpenSSL・`htpasswd`を使い、認証情報をファイルやコマンド履歴に書かずにSecretを作る例です。`htpasswd` は `apache2-utils` 等で提供されます。

```bash
kubectl create namespace simworkflow

{
  printf 'access-key=%s\n' "$(openssl rand -hex 12)"
  printf 'secret-key=%s\n' "$(openssl rand -hex 32)"
} | kubectl -n simworkflow create secret generic simworkflow-s3-credentials \
    --from-env-file=/dev/stdin

{
  printf 'username=argo\n'
  printf 'password=%s\n' "$(openssl rand -hex 32)"
} | kubectl -n simworkflow create secret generic simworkflow-postgresql-credentials \
    --from-env-file=/dev/stdin

# Registryのパスワードを対話入力。後でCLIとimagePullSecretにも同じ値を使います。
{
  printf 'htpasswd=%s\n' "$(htpasswd -nB simworkflow)"
  printf 'http-secret=%s\n' "$(openssl rand -hex 32)"
} | kubectl -n simworkflow create secret generic simworkflow-registry-auth \
    --from-env-file=/dev/stdin
```

Kubernetes Secret自体の管理・暗号化・アクセス制限はクラスタ側で行います。ChartはSecretの値を参照するだけで、Helmのvaluesや出力へ複製しません。

## 一式をインストールする

リポジトリのルートで依存チャートを取得し、構成を検証します。

```sh
helm repo add argo https://argoproj.github.io/argo-helm
helm dependency build charts/simworkflow
helm lint charts/simworkflow --strict
```

[examples/ingress.yaml](examples/ingress.yaml) のホスト名、Ingressクラス、TLS Secret名を自分の環境へ変更してください。認証付きレジストリでは下記の [イメージ取得用Secret](#イメージ取得用secret) を用意し、同じvaluesファイルに設定を追加してから実行します。

```sh
helm upgrade --install simworkflow ./charts/simworkflow \
  --namespace simworkflow \
  -f charts/simworkflow/examples/ingress.yaml \
  --wait --wait-for-jobs --timeout 15m
```

ingress-nginx以外ではアップロード容量・転送時間・バッファ設定を調整します。証明書は別途用意してください。

既定のServiceはClusterIPです。Ingressの代わりに `s3.service.type`、`registry.service.type`、`argo-workflows.server.serviceType` へ `LoadBalancer` / `NodePort` を設定することもできます。HTTPレジストリから取得するノードではcontainerdなどの設定も必要です。Dockerで直接pushする場合と [CLIのアップロード](../../docs/agent-build.md#認証と一時ディスク容量) ではHTTP接続の設定が異なります。Chartはノード設定を変更しません。

**S3の `s3.externalURL` はCLIと実験Podの両方から、`registry.externalURL` はCLI・Dockerのビルド環境・全実験ノードから到達できるURLにします。** `localhost` のport-forwardはS3の署名付きURLやノードのimage pullには使えません。IngressはS3のHostとパスを書き換えずに転送し、TLS証明書をCLI・Pod・ノードで信頼できるようにします。

既存K3sでHTTPレジストリを使う場合は、対象ノードを `k3s_nodes` にまとめ、イメージ参照と同じホスト名・ポートを指定します。

```sh
ansible-playbook -i inventory.ini ops/ansible/k3s-http-registry.yml \
  -e registry_host=registry.lab.example:30500 --check
ansible-playbook -i inventory.ini ops/ansible/k3s-http-registry.yml \
  -e registry_host=registry.lab.example:30500
```

このplaybookは変更したノードでK3sを再起動します。[運用上の注意](../../ops/ansible/README.md#httpレジストリの注意点) を確認してください。

同梱サービスのURLを省略するとCLI設定は `.svc` を使います。外部から使う場合は `cli.argoURL`、`s3.externalURL`、`registry.externalURL` を指定します。既存Argoの `argo.externalURL` より `cli.argoURL` が優先されます。

## イメージ取得用Secret

認証付きレジストリでは実験用の名前空間にpull権限を持つ `kubernetes.io/dockerconfigjson` Secretを作り、valuesに指定します。CLIの認証情報とは別に必要です。

```yaml
workflow:
  imagePullSecrets:
    - name: simworkflow-registry-pull
```

`workflow.serviceAccount.create: false` の場合、既存ServiceAccountの `imagePullSecrets` は管理者が設定します。Argo Controller/ServerのSecretやPodへRegistryのパスワードを渡す必要はありません。

## CLIを接続する

以下はリリース名・名前空間ともに `simworkflow` の例です。`config.yaml` を上書きするため、新しい作業ディレクトリで実行します。

```sh
# 接続先だけを出力します。認証情報は含みません。
kubectl -n simworkflow get configmap simworkflow-cli-config \
  -o jsonpath='{.data.config\.yaml}' > config.yaml

simworkflow --config ./config.yaml credentials set s3
simworkflow --config ./config.yaml credentials set argo
simworkflow --config ./config.yaml credentials set registry
simworkflow --config ./config.yaml config check --connect
```

S3はSecretの `access-key` と `secret-key`、レジストリはhtpasswd作成時のユーザー名とパスワードを入力します。自動生成したS3キーの確認は管理者が行い、公開ログや共有端末に出力しないでください。

```sh
kubectl -n simworkflow get secret simworkflow-s3-credentials -o jsonpath='{.data.access-key}' | base64 --decode
kubectl -n simworkflow get secret simworkflow-s3-credentials -o jsonpath='{.data.secret-key}' | base64 --decode
```

Argoの既定は `client` 認証です。次の短期トークンを `credentials set argo` に入力し、期限後は再発行します。有効期間はAPI Serverの設定に依存します。

```sh
kubectl -n simworkflow create token simworkflow-client --duration=1h
```

実行用ServiceAccountを変更したら `submit --service-account NAME` を指定します。`config.yaml` を [共通設定の保存先](../../docs/configuration.md) に置くと `--config` を省略できます。

## 既存サービスへ切り替える

[examples/existing-services.yaml](examples/existing-services.yaml) では全サービスを無効化し、SimWorkflowのRBACと認証情報を含まないCLI ConfigMapだけを導入します。Argoの実行名前空間へインストールしてください。既存リソースをHelmで取り込む処理はありません。

```sh
helm upgrade --install simworkflow ./charts/simworkflow \
  --namespace argo-workflows \
  -f charts/simworkflow/examples/existing-services.yaml
```

既存ServiceAccountを使う場合は、作成を無効化し、使用する名前を指定します。ChartのRoleBindingはそのアカウントへ権限を付与します。

```yaml
workflow:
  serviceAccount: { create: false, name: existing-worker }
  clientServiceAccount: { create: false, name: existing-client }
```

既存RBACを使う場合は `workflow.rbac.create: false` も指定し、送信・停止・削除・executor権限を確認します。手動適用したリソースとの所有権の競合を避けられます。

各サービスは独立に切り替えられます。既存S3の場合、`s3.enabled: false` と `s3.externalURL` を指定し、バケットを用意済みなら `s3.bucketInit.enabled: false` にします。作成Jobを使う場合だけ、S3用Secretをクラスタへ用意します。リージョン・パス形式は既存サービスへ合わせます。

[外部PostgreSQLの例](examples/external-postgresql.yaml) ではArgoと同じ名前空間にDB接続Secretを用意します。初回マイグレーションに必要なテーブル作成権限を与え、Controllerの初期化を待ちます。

## リソース・永続データ

PostgreSQLは `postgresql.resources`、RustFSは `s3.resources`、Registryは `registry.resources`、Argoは `argo-workflows.controller.resources` / `argo-workflows.server.resources` でCPU・メモリを変更します。実験Podのリソースと並列数は従来どおり実験YAMLへ指定します。大規模実験で必要なArgoの設定は `argo.controllerConfig` へ追加します。`persistence` は `argo.persistence` / `postgresql` から生成するため、この追加設定では上書きできません。

```yaml
postgresql:
  resources:
    requests: { cpu: "1", memory: 2Gi }
    limits: { cpu: "2", memory: 4Gi }
  persistence: { storageClass: fast-ssd, size: 50Gi }
s3:
  persistence: { storageClass: bulk-storage, size: 1Ti }
argo-workflows:
  controller:
    resources:
      requests: { cpu: "1", memory: 2Gi }
      limits: { cpu: "4", memory: 8Gi }
```

各 `persistence.storageClass` は空でクラスタ既定、`"-"` でStorageClassなしです。既存PVCは `persistence.existingClaim` で指定し、Chartでは作成しません。空でなければ、PVCのサイズ・StorageClassは既存側で管理します。ボリュームは各コンテナのfsGroup（PostgreSQL:999、RustFS:10001、Registry:10000）で書き込める必要があります。NFSのroot squash等はストレージ側で調整してください。

同梱のDB・S3・Registryは各1Podで、HA構成やバックアップ機構は含みません。データ容量・バックアップ・復旧手順は運用環境に合わせて用意し、必要なら外部のHAサービスへ切り替えます。イメージやDBのメジャーバージョンを変更する際のデータ移行は自動実行しません。

Argoの状態オフロードとアーカイブは有効です。WorkflowにTTLはなく、完了Podは10分後に削除されます。必要なログは実験YAMLの `outputs.collect` でS3へ保存します。

`helm uninstall` でも既定のPVCは `helm.sh/resource-policy: keep` により残します。Secretも外部管理なので削除しません。PVC・バックアップを破棄する場合は別途明示的に操作してください。DBやS3のSecretの変更は、既存DBユーザーのパスワード変更やコンテナの再起動まで自動では行いません。

## 検証・パッケージ化

```sh
helm repo add argo https://argoproj.github.io/argo-helm
helm dependency build charts/simworkflow
helm lint charts/simworkflow --strict
SIMWORKFLOW_HELM_TEST_REQUIRED=1 go test -v ./charts/simworkflow/tests
helm template simworkflow ./charts/simworkflow --namespace simworkflow
helm package charts/simworkflow --destination dist
```

生成テストでは既存サービス、外部DB、Ingress、PVC、権限、CLI設定を検証します。通常のGoテストでは依存チャートがないとスキップされるため、上記と専用CIでは検査を必須にしています。

参照：[Argo公式Chart](https://github.com/argoproj/argo-helm/tree/main/charts/argo-workflows)、[Argo永続化](https://argo-workflows.readthedocs.io/en/release-4.1/workflow-archive/)、[RustFS](https://docs.rustfs.com/en/installation/container/docker)、[Distribution設定](https://distribution.github.io/distribution/about/configuration/)。
