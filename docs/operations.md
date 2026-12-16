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

## 更新

更新前备份，保留旧程序 / 镜像。启动包含建表和 ALTER，并非所有旧程序都兼容新结构。不要假定回退镜像能回退数据库。面板 Agent 升级校验 SHA-256，无健康回滚；容器节点通过镜像发布更新。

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
