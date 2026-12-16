# 快捷部署

本指南不依赖已发布的容器镜像。获取源码后从仓库根目录构建。Linux / Windows x64 与 Linux arm64 支持，macOS 暂不支持构建，因为升级激活代码仅提供 Linux、Windows 实现。

## 选择部署方式

| 方式 | 用途 | 前提 |
|---|---|---|
| Docker Compose | 推荐快速启动中心及 PG | Go、Docker、Compose |
| Docker | 接入已有 PostgreSQL | 可访问的 PG，持久化目录 |
| Linux 二进制 | 轻量部署中心或 Agent | PG、ping、受信任 CA |
| Windows 二进制 | 本机试用或 Windows Agent | PowerShell 7、PG |
| systemd | Linux 常驻服务 | sudo、systemd |
| Kubernetes | 集群运行中心 / Agent | 已有 PG、镜像仓库、存储类 |

## 构建发布包

Linux 根目录执行。

~~~bash
sh scripts/build-release.sh
~~~

Windows PowerShell 7 执行。

~~~powershell
./scripts/build-release.ps1
~~~

输出到 deploy/releases，包含 Linux amd64、arm64、Windows amd64。该目录不提交 Git。没有 Go 时需要维护者分发上述可信发布包；目前没有可引用的官方镜像或二进制下载网址。

## Docker Compose 一键启动

~~~bash
cp deploy/.env.example deploy/.env
# 编辑 deploy/.env，设置随机 POSTGRES_PASSWORD 与 ADMIN_PASSWORD
cd deploy
docker compose up -d --build
docker compose ps
docker compose logs --tail=100 server
~~~

Compose 等待 PG 健康和配置初始化完成后启动中心。config 卷保存 server.json，database 卷保存 PG。8090 默认仅绑定回环，PG 不映射宿主端口。

~~~bash
ssh -N -L 18090:127.0.0.1:8090 user@server
~~~

本地访问 http://127.0.0.1:18090。首次账号 admin，初始密码取 ADMIN_PASSWORD，后续以数据库账号为准。

若要让 Agent 从 VPN 接入，推荐 HTTPS 反向代理转发至本机 8090。也可将 .env 的 PROBEPILOT_BIND_IP 改为特定 VPN IP，通过受控隧道接入。不要直接填 0.0.0.0 向公网开放。

停止使用 docker compose down，保留卷。docker compose down -v 会删除数据库与配置，不能用于正常更新。升级执行 docker compose up -d --build，更新前先备份。

## Docker 单容器中心

使用已有 PG，先在根目录构建镜像并创建配置目录。

~~~bash
docker build -t probepilot:local .
mkdir -p runtime
printf '{"Agents":{},"Tasks":[],"Targets":[]}' > runtime/server.json
sudo chown -R 65534:65534 runtime
sudo chmod 700 runtime
sudo chmod 600 runtime/server.json
cp deploy/server.env.example runtime/server.env
# 编辑 runtime/server.env，填写 PG 地址、密码和管理员初始密码
chmod 600 runtime/server.env
docker run -d --name probepilot --restart unless-stopped   --env-file runtime/server.env   -p 127.0.0.1:8090:8090   -w /config   -v "$PWD/runtime:/config"   -v "$PWD/deploy/releases:/usr/local/bin/releases:ro"   probepilot:local
~~~

容器中的 127.0.0.1 指容器本身，PGHOST 应使用可访问的数据库地址。

## Linux 二进制中心

以下示例使用 amd64，arm64 替换包名。需要已创建的空库和有建表权限的 PG 用户。示例在新的独立目录中执行，不覆盖已有配置。

~~~bash
mkdir -p run/server
cp deploy/releases/probepilot-linux-amd64 run/server/probepilot
chmod +x run/server/probepilot
printf '{"Agents":{},"Tasks":[],"Targets":[]}' > run/server/server.json
cp deploy/server.env.example run/server/server.env
chmod 600 run/server/server.env run/server/server.json
# 编辑 run/server/server.env，修改连接参数，并将 LISTEN 设为 127.0.0.1:8090
cd run/server
set -a
. ./server.env
set +a
./probepilot
~~~

需安装受信任 CA，ICMP Agent 还需系统 ping。Server 默认 LISTEN 为 127.0.0.1:8090，必须从 server.json 所在目录启动。程序目录同级 releases 放置发布包，才能使用面板下载 / 升级。

## Windows 二进制中心

PowerShell 7，先运行发布包构建脚本。以下在新的 run/windows 目录中执行。

~~~powershell
New-Item -ItemType Directory run/windows -Force
Copy-Item deploy/releases/probepilot-windows-amd64.exe run/windows/probepilot.exe
'{"Agents":{},"Tasks":[],"Targets":[]}' | Set-Content run/windows/server.json -Encoding utf8NoBOM
$env:DATABASE_URL='host=127.0.0.1 port=5432 dbname=probepilot user=probepilot sslmode=disable'
$env:PGPASSWORD='CHANGE_ME_DATABASE_PASSWORD'
$env:ADMIN_PASSWORD='CHANGE_ME_ADMIN_PASSWORD'
$env:LISTEN='127.0.0.1:8090'
Set-Location run/windows
./probepilot.exe
~~~

PG 需单独部署；远程数据库建议启用证书验证。不要上传运行目录到公开仓库。

## systemd 中心

将二进制放到 /opt/probepilot/probepilot，创建 /var/lib/probepilot/server.json 和 /etc/probepilot/server.env。按 deploy/server.env.example 配置连接。

~~~bash
sudo useradd --system --home /var/lib/probepilot --shell /usr/sbin/nologin probepilot
sudo install -d -o probepilot -g probepilot /var/lib/probepilot
sudo install -d -m 700 /etc/probepilot
sudo install -d /opt/probepilot
sudo install -m 755 deploy/releases/probepilot-linux-amd64 /opt/probepilot/probepilot
sudo sh -c 'test -e /var/lib/probepilot/server.json || printf "{"Agents":{},"Tasks":[],"Targets":[]}" > /var/lib/probepilot/server.json'
sudo chown probepilot:probepilot /var/lib/probepilot/server.json
sudo chmod 600 /var/lib/probepilot/server.json
sudo install -m 600 deploy/server.env.example /etc/probepilot/server.env
# 编辑 /etc/probepilot/server.env，填入真实值，LISTEN 使用回环地址
sudo cp deploy/systemd/probepilot-server.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now probepilot-server
sudo journalctl -u probepilot-server -f
~~~

下载包应放 /opt/probepilot/releases，保证 probepilot 用户可读。PG 为外部依赖，启动前需已就绪。

## Agent 六种快捷接入

先在管理 → 服务端地址维护节点能访问的 HTTPS / VPN 地址，再在来源管理 → 注册新节点生成配置。注册码 15 分钟有效且只可用一次，每台 Agent 单独注册。

| 页面标签 | 执行方式 |
|---|---|
| Linux | 下载、chmod 后直接运行 |
| Windows | PowerShell 下载后直接运行 |
| Docker | 生成 Dockerfile、本地构建并 docker run |
| Compose | 构建本地镜像，生成 compose.yaml 并启动 |
| systemd | 下载二进制，创建服务并启用 |
| Kubernetes | 生成单副本 Deployment 和 PVC，替换镜像后 apply |

Docker、K8s 的 Agent 必须持久化 /data 身份目录。一个身份文件只由一个进程使用，不能复制给多台机器。Linux 自动安装模板需要 curl、sudo、systemd；模板的 systemd Agent 当前以 root 运行，部署方可改为专用用户并确认 ICMP 权限。

## Kubernetes 中心

~~~bash
docker build -t registry.example.com/ops/probepilot:VERSION .
docker push registry.example.com/ops/probepilot:VERSION
kubectl create namespace probepilot
cp deploy/k8s/server-secret.example.yaml /tmp/probepilot-secret.yaml
# 修改 PG 参数、初始管理员密码，勿提交实际 Secret 到仓库
kubectl apply -f /tmp/probepilot-secret.yaml
# 将 deploy/k8s/server.yaml 的 image 替换为已推送镜像
kubectl apply -f deploy/k8s/server.yaml
kubectl -n probepilot rollout status deployment/probepilot
kubectl -n probepilot port-forward service/probepilot 18090:8090
~~~

模板接入外部 PG，仅创建 ClusterIP，不包含公开 Ingress。需要默认 StorageClass，中心使用单副本与 Recreate 策略，避免多个写配置进程。程序同级 releases 需要另行随镜像构建或挂卷，模板默认不包含发布包。离线环境需预先导入基础镜像与依赖。

## 验证与限制

/healthz 仅表示 HTTP 进程可响应，不能代表 PG、Agent 或探测目标健康。首次登录后注册 Agent、创建一个内网 HTTP 目标、保存并下发任务，检查结果更新时间。

本指南的 Compose / K8s 已静态检查，systemd 和容器安装未实机验收。平台镜像 tag 为示例基础版本，应由部署方固定所验证的具体版本或 digest。

参考 [Compose 依赖启动](https://docs.docker.com/compose/how-tos/startup-order/)、[Kubernetes Deployment](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/)、[systemd service](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html)。
