# 运维与排障

## 备份恢复

必须同时备份 PG 和 server.json。建议维护窗口停止中心写入，PG 保持运行。以下从 deploy 目录执行。

~~~bash
docker compose stop server
docker compose exec -T postgres pg_dump -U probepilot -d probepilot -Fc > probepilot.dump
docker compose run --rm --no-deps --entrypoint cat server /config/server.json > server.json.backup
docker compose start server
~~~

备份含连接串和节点令牌，请加密保管并自行设保留期。还需保护 .env 和实际 Agent 身份文件。不要上传到 Git。

恢复到新部署的空库，先启动 postgres 和 init。确认没有重要数据后再操作新库。

~~~bash
docker compose up -d postgres init
docker compose exec -T postgres pg_restore -U probepilot -d probepilot --no-owner < probepilot.dump
docker compose run --rm --no-deps -T --entrypoint sh server -c 'cat > /config/server.json' < server.json.backup
docker compose up -d server
~~~

发布包是可重建产物，重新放入 deploy/releases 即可。恢复后用实际节点验证，不应只检查页面可打开。

## 更新已有部署

### Docker Compose

以下从已有源码仓库根目录开始。更新会短暂停止中心，已升级的 Agent 可缓存结果并在恢复后补传。先完成备份，再拉取代码。

~~~bash
cd deploy
mkdir -p backups
stamp=$(date +%Y%m%d-%H%M%S)

# PG 保持运行，暂时停止中心，保证配置与数据库备份一致
docker compose stop server
docker compose exec -T postgres pg_dump -U probepilot -d probepilot -Fc > "backups/database-$stamp.dump"
docker compose run --rm --no-deps --entrypoint cat server /config/server.json > "backups/server-$stamp.json"
docker compose start server

cd ..
git status --short
git pull --ff-only origin main
cd deploy
docker compose up -d --build server
docker compose ps
docker compose logs --tail=100 server
~~~

确认两个备份文件存在且命令成功后再更新。如 git pull 提示本地改动，先保留自己的修改再处理，不使用强制重置。浏览器更新后 Ctrl+F5 强制刷新。

普通界面更新只需重建 Server，不必更新 Agent。需要新版探测或可靠性能力时，先在源码根目录运行 sh scripts/build-release.sh（需 Go），重建 deploy/releases，随后在面板来源管理中升级直接运行的 Agent。容器 Agent 更新镜像并重建，身份卷保留。

升级保留原 .env 和数据卷。旧 .env 的配置不会因示例变更自动更新，例如对外监听需将 PROBEPILOT_BIND_IP 改为 0.0.0.0。正常更新不要运行 docker compose down -v，也不要删除 config 或 database 卷。

### 二进制或 systemd

1. 备份 PostgreSQL、server.json、环境文件，保存旧二进制。
2. 拉取代码，在仓库根目录 go build -buildvcs=false -o probepilot .。
3. 停止 Server。systemd 使用 sudo systemctl stop probepilot-server，手动进程使用原启动方式停止。
4. 用新二进制替换原程序，保留工作目录、环境变量及 releases。
5. systemd 使用 sudo systemctl start probepilot-server，并检查 sudo journalctl -u probepilot-server -n 100。手动部署按原环境重新启动。
6. 验证登录、节点联系、最新采样和历史查询，浏览器强制刷新。

Windows 替换可执行文件前必须先停止占用它的进程，不覆盖配置和 Agent 身份文件。

### Kubernetes

先完成数据库与配置 PVC 备份，构建并推送新的不可变镜像标签，修改 Deployment 镜像后执行 kubectl apply -f deploy/k8s/server.yaml，检查 kubectl -n probepilot rollout status deployment/probepilot 及 Pod 日志。保持单副本和 Recreate 策略，保留 Secret 与 PVC。实机验证状态见验收文档。

### 回退说明

启动包含数据库建表和 ALTER。回退程序不等于回退数据库，数据库变更后不能承诺旧版本兼容。必要时按“备份恢复”章节恢复到独立环境验证，再安排切换。面板 Agent 升级尚无自动健康回滚。

## 常见问题

| 现象 | 检查 |
|---|---|
| 页面不能打开 | 容器日志、LISTEN、端口映射、服务器 IP、防火墙和安全组 |
| Agent 无法注册 | 从 Agent 测试 Server 地址、VPN、证书、15 分钟码有效性 |
| 节点在线但无任务 | 草稿是否下发、来源和目标是否正确、检测是否暂停 |
| Agent 失联 | 15 秒轮询请求、代理日志、网络、身份文件，不自动删除 |
| 修改 ADMIN_PASSWORD 不生效 | 已有账号存数据库，页面修改密码 |
| 只读探测成功但库可写 | 探测方式不是预期状态，另设必须只读 |
| 状态校验失败 | 数据库状态命令权限与版本，不能视作可用 |
| ICMP 失败 | 系统 ping、权限、容器 NET_RAW、目标 ICMP 策略 |
| 安装下载 404 | releases 是否位于 Server 可执行文件同级 |
| 升级按钮不显示 | 已最新、未上报平台 / 版本、缺少匹配发布包 |
| Webhook HTTP 200 但发送失败 | 平台业务错误、签名密钥、群机器人关键词或限流 |
| 首次出现灰色历史 | 无采样、离线或过期；灰色不计为正常 |
| 磁盘增长 | samples 保留期、告警日志、PG WAL、备份分别检查 |

## 排障输出

提交问题时提供操作系统、架构、部署方式、构建哈希、脱敏日志和复现步骤。不提交连接串、Token、机器人 URL、注册码、身份文件或数据库备份。健康接口仅做进程存活检查，PG 不可达需单独监控。
