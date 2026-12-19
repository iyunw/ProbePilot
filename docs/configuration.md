# 配置参考

## Server 环境变量

| 名称 | 必需 / 默认 | 说明 |
|---|---|---|
| DATABASE_URL | 必需 | pgx 连接串或 URI |
| ADMIN_PASSWORD | 必需 | 首次创建 admin 使用；重启仍需提供，已有管理员不被覆盖 |
| LISTEN | 0.0.0.0:8090 | HTTP 监听地址，默认所有网卡 |
| PGPASSWORD | 可选 | 不在连接串写密码时由 PG 驱动读取 |
| PGHOST / PGPORT / PGDATABASE / PGUSER | 可选 | 驱动默认值，显式连接串优先 |

推荐 DATABASE_URL 使用 host=db port=5432 dbname=probepilot user=probepilot sslmode=verify-full，PGPASSWORD 单独注入。远程证书需按实际 CA 配置。容器内专用网络示例使用 sslmode=disable，不等于公网可用配置。

## 文件与数据库

所有服务端业务配置与数据统一保存到 PostgreSQL：目标及连接凭证、已下发任务、草稿、静态节点令牌保存在 application_config；注册节点、注册码、节点状态、任务确认、升级记录、历史样本、账号、会话、地址列表、保留设置、告警策略、维护窗口及通知记录保存在对应表中。页面保存成功表示数据库写入已成功，写入失败不会更新内存配置。

升级兼容：只有 application_config 尚无配置记录时，启动才从工作目录的 server.json 导入旧配置；文件不存在则初始化空配置，文件损坏会报错停止。导入成功后以 PG 为准，不再读写该文件。即使数据库配置为空，也不会重新导入旧文件。升级前保留旧文件/卷，启动后核对任务与草稿，并重新备份 PG。

全新部署无需创建 server.json。启动自动执行建表 / 兼容性 ALTER，目前只支持单个 Server 写入。

PG 备份涵盖服务端业务状态，但连接 PG 所需的环境变量、TLS/VPN 配置、Agent 本机身份与缓存仍需另行保护。迁移前的旧 PG 备份没有 JSON 中的任务和目标；文件和卷已丢失时，此升级不能补回这些数据。

## Agent 参数

~~~text
probepilot agent --server https://probe.internal.example.com --enroll CODE --state /data/agent-identity.json
probepilot agent --state /data/agent-identity.json
~~~

--server 初始可从 SERVER 环境变量读取。--state 默认当前目录 agent-identity.json。已存在身份文件时复用；文件包含 Server、Node、Token，需保护。旧式 SERVER、NODE、TOKEN 仍可用作无文件接入。

Agent 主动每 15 秒拉任务；失败约 5 秒重试。节点连续 45 秒未联系在来源页显示失联，告警阈值独立配置。暂停节点返回空任务，允许在途操作结束，结果不再入库。

## 探测与通知

Every 和 Timeout 单位为秒，周期必须大于超时，最大周期 86400。数据库 Mode 支持 readonly / readwrite；Expected 支持空、readonly、writable。HTTP 默认 GET 与 2xx，具体在操作手册。

通知策略由页面存 PG，旧的 WEBHOOK 环境变量不再驱动新告警流程。通知请求不自动跟随重定向，默认发送超时 5 秒。Telegram 需要中心能访问其 API。

## 可靠性参数

AGENT_CONCURRENCY 默认 16，可配置 1–256。同任务不重叠，超出并发上限跳过该轮并累计计数。身份文件旁的 .cache 目录保存 tasks.json、counters.json 与 queue。缓存含目标凭证，需要和身份文件同等保护。

任务快照有效期为一小时，中心不可达时继续最后快照，到期暂停。队列上限为 10000 条或约 100 MB，满后丢弃新结果并报告计数，不无限增长。文件写入并 Sync 后确认落盘，重启继续补传。运行数量、队列数量和计数每约 15 秒报告，并非逐秒实时。

节点来源页显示目标版本、应用版本和执行统计。版本是节点任务快照哈希，暂停会产生空任务版本。旧 Agent 没有确认能力，需要升级。新版与老版 /tasks 接口兼容。

## 历史查询

GET /history/search 使用 start、end（RFC3339）、node、target、status 可选过滤。每页最多 500，More 为 true 时用末行 Time/ID 传 before/id 继续。format=csv 导出当前页。返回整个选定范围样本计数、成功率、成功耗时均值/最大值，以及约 300 桶趋势。查询有 12 秒超时，大数据量时应缩小范围。旧 /history 接口保留供时间线使用。

维护窗口由 /admin/maintenance 管理，支持全局、节点、目标或指定路径。只暂停告警，继续探测。对应的待发消息标为 suppressed，避免过期后补发。

## Agent 本机服务发现

来源管理 → 服务发现，勾选开启；默认关闭。新版 Agent 每约 15 秒枚举本机 TCP 监听端口并上报，开关和最近结果持久化到 PG。列表显示更新时间，关闭后保留最近结果，旧结果不代表服务仍在监听。Linux 依赖 ss（iproute2），Windows 使用 netstat；不读取进程命令行、密码或数据库内容。枚举失败显示错误，不应视为没有服务。

勾选服务后生成 TCP 目标和任务草稿（周期 30 秒、超时 3 秒），需要进入任务管理下发才执行。重复生成跳过已有同名任务；数据库类型、凭证和 HTTP 规则需另行编辑。通配地址转为回环地址，仅用于对应节点本机探测。容器中只发现当前网络命名空间服务；需要宿主机范围时使用宿主机原生 Agent，或按环境配置宿主网络。UDP 不在初版范围内。只读账号不能访问发现配置或结果。
