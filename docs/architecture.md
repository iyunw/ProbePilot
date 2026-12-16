# 系统架构

## 当前实现

~~~mermaid
flowchart LR
  U[管理员 / 只读用户] --> S[Go HTTP Server]
  A[Agent] -->|15 秒轮询 / 结果上报| S
  A --> T[探测目标]
  S --> P[(PostgreSQL)]
  F[旧 server.json] -. 首次导入 .-> S
  S --> N[通知平台]
~~~

Go 单体服务内嵌 web/live.html，使用 net/http。一个程序通过 agent 子命令切换为节点角色。前端原生 HTML / JS / SVG，无需 Node 构建。web/index.html 与 views.js 是历史模拟原型。

Agent 从中心领取任务，按本地周期启动探测，使用超时 context 约束操作。连接异常时沿用进程内旧任务，结果先落磁盘队列，再异步上报。默认最多 16 并发，同任务不重叠；任务租约一小时，采样携带执行 ID、版本和原采样时间。

任务以 Node + Name 标识，修改名称影响历史路径归属。新版 Agent 上报原采样时间；旧 Agent 缺失时间时使用中心接收时间。Draft 与 Tasks 存文件，保存和发布分离，目标更新会影响关联任务。

## 源码地图

| 文件 | 职责 |
|---|---|
| main.go | 启动、路由、任务、结果、查询、清理 |
| agent.go | 调度、PG / Redis / 网络协议探测 |
| http.go | HTTP 请求与断言 |
| database.go、mongodb.go | MySQL / ClickHouse / MongoDB |
| enrollment.go | 一次性注册、节点状态、启停删除 |
| upgrade*.go | 程序下载校验和平台激活 |
| alerts.go、channels.go | 告警状态、队列、通知适配 |
| users.go、sessions.go | 哈希密码、权限、会话 |
| server_addresses.go | 统一接入地址列表 |
| web/live.html | 实际控制台 |

## 数据存储

samples 存探测结果，policy 存保留天数。registered_agents、enrollments、node_presence、agent_upgrades 存节点身份与状态。app_users、web_sessions 存账号和会话。alert_settings、alert_states、alert_events 存策略、故障状态与投递。server_addresses 存接入列表。

告警 worker 每 5 秒评估状态和处理发送队列。状态迁移和事件入队用事务实现，通知在事务外发送。发送是尽力投递，崩溃重试可能重复，不具备跨多 Server worker 的完整抢占机制。

## 访问与接口

管理员配置路径为 /admin/*，只读用户仅允许 GET /、/me、/state、/history 和退出。监控响应剔除连接串、HTTP 请求配置；只读失败原因统一脱敏。角色在服务端强制验证。

Agent 使用独立 Bearer Token 访问 /tasks、/report、/agent/upgrade、/agent/binary。/enroll 使用一次性随机码，中心仅存注册码哈希。/downloads/* 是公开二进制下载路由，应通过部署网络限制。密码为 bcrypt，登录会话保存 token 哈希，Cookie HttpOnly / SameSite Strict，有效期 12 小时。Basic Auth 兼容接口仍存在。

## 部署约束与规划

目前只支持一个写入中心。多个副本的配置缓存、调度和通知没有分布式协调，不应直接 scale。/healthz 不检查 PG。中心停止时 Agent 无法上报，中心自身也无法发送告警，应另设独立外部监控。

尚未实现的设计包括分区 / 降采样、高可用、多租户、mTLS、凭证加密、审计日志、发布签名及升级回滚。参考早期设计时不要将这些视为已上线。

## 可靠性版本补充

samples 新增 exec_id、revision，(node,exec_id) 部分唯一索引实现新版 Agent 幂等。agent_execution 保存每节点应用确认和运行统计；maintenance 保存静默作用范围及时间。

任务版本按节点排序后的完整任务 JSON 计算 SHA-256。每次领取返回一小时租约；落盘快照后确认，状态上报成功不等同于所有探测均正常。结果先落盘，经最多 16 并发执行后按队列发送，目标配置密钥也随任务缓存于身份文件旁，需限制目录权限。

历史原始样本长期保留仍依赖单表 PG，新增时间索引和查询超时，没有预聚合表。持续大规模部署仍需实测容量。

服务端配置集中存储于 application_config 的单条 JSONB 记录，内存仅作缓存。目标、任务草稿和发布在数据库写入成功后生效，节点删除与配置变更使用同一事务；首次启动加事务锁导入旧 JSON，后续以数据库为准。
