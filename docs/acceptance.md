# 本地可靠性与历史查询验收

## 已执行

| 项目 | 验证 |
|---|---|
| Agent 磁盘缓存与重启补传 | 测试子进程断网、强制停止、重启后补传 |
| 并发限制 | 设为 2，六条任务实测不超过 2 并发 |
| 结果幂等 | PG 重复 Execution 只入库一次 |
| 时间和版本 | 保留 SampledAt，旧版本结果不覆盖当前实时状态 |
| 历史分页 | PG 1100 条记录，500 条一页，游标无重复 |
| 维护窗口 | 指定节点目标、到期恢复、其他目标不受影响 |
| 其他回归 | PG 只读/读写、通知适配、合并、角色权限、任务单节点下发 |
| 前端 | 隔离浏览器验证历史查询及维护页面 |

## 执行五数据库真实验收

在有 Docker、Compose、Go 的 Linux 测试机，运行 sh scripts/acceptance.sh。专用临时服务只绑定本机 15432、16379、13306、18123、17017，使用测试密码。不要用于生产。

脚本会拉取数据库镜像，等待健康后执行真正的只读、读写和预期状态检查。结束后保留服务方便检查，按脚本提示清理。脚本未在当前机器运行，不能视作已通过验收。

可在自备隔离实例上设置 ACCEPTANCE_PG、ACCEPTANCE_REDIS、ACCEPTANCE_MYSQL、ACCEPTANCE_CLICKHOUSE、ACCEPTANCE_MONGODB 后执行 go test -run TestDatabaseServices -v。会写入专用探测表/集合，测试账号需对应权限。

## 待环境验收

- Docker Compose 中心首次启动、升级、卷恢复。
- Docker 单容器接已有 PG。
- systemd 服务开机启动、重启和 Linux 升级保持 PID。
- Kubernetes Secret、PVC、Recreate、Pod 重建后身份持久化。
- Redis、MySQL、ClickHouse、MongoDB 的真实主从、只读账号、故障与恢复。
- PostgreSQL 大数据保留期查询性能和磁盘上限。

当前开发机无 Docker、kubectl 或可用 WSL 发行版，因此上述项目标记待执行。按用户选择先完成本地开发，保留清单。
