# 接口概览

当前接口为内部开发接口，未承诺版本兼容。浏览器使用登录会话 Cookie；Basic Auth 兼容管理员和只读账号。POST JSON 接口使用 Content-Type: application/json。只读权限不是前端约定，服务端会返回 403。

## 管理与监控

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | /healthz | 公开进程存活 |
| GET / POST | /login | 登录页面 / 表单登录 |
| POST | /logout | 撤销当前 Cookie 会话 |
| GET | /me | 当前账号名称与角色 |
| GET | /state | 最新状态、每条任务最近 60 条采样、安全节点状态 |
| GET | /history | 每条已发布路径最多 10000 条保留期内采样 |
| GET / POST | /admin/users | 账号列表 / 创建重置删除只读账号及修改本人管理员 |
| GET / POST | /admin/server-addresses | 接入地址列表 |
| GET | /admin/nodes | 节点状态与升级信息 |
| POST | /admin/nodes/toggle | Node、Paused |
| POST | /admin/nodes/delete | Node，删除关联任务与吊销凭证 |
| POST | /admin/nodes/upgrade | Node，触发升级 |
| POST | /admin/enrollments | Node，生成注册码 |
| GET | /admin/tasks | 草稿、目标与节点名称 |
| POST | /admin/drafts | 保存完整任务草稿数组 |
| POST | /admin/tasks | 下发任务数组，node 查询参数限定单节点 |
| POST | /admin/targets | 保存完整目标数组 |
| GET / POST | /admin/alerts/settings | 告警策略 |
| GET | /admin/alerts/records | 最近 200 条投递事件，不返回渠道密钥 |
| POST | /admin/alerts/test | 真实发送单个渠道测试通知 |
| POST | /policy | JSON 正整数，历史样本保留天数 |

只读用户允许 GET /、/me、/state、/history 以及 POST /logout。其余管理接口拒绝。/tasks 不是人类用户接口。

查看实时状态时 curl 会提示输入密码。

~~~bash
curl --user admin http://127.0.0.1:8090/state
~~~

任务数组示例，目标名称必须已存在。完整保存会替换草稿，不是增量追加。

~~~json
[
  {"Node":"shanghai","Name":"订单API","Every":10,"Timeout":3}
]
~~~

下发单节点使用 POST /admin/tasks?node=shanghai，传入完整已保存任务数组，Server 仅替换该节点生效任务。HTTP、数据库参数由目标目录展开。

## Agent

| 方法 | 路径 | 认证 |
|---|---|---|
| POST | /enroll | 单次 Code |
| GET | /tasks | Node 请求头 + Bearer Token |
| POST | /report | Node + Bearer Token，Name / OK / MS / Stage |
| POST | /agent/upgrade | Node + Bearer Token，平台、当前哈希和升级结果 |
| GET | /agent/binary | Node + Bearer Token，按平台下载 |
| GET | /downloads/{name} | 公开发布包，应限制网络 |

当前只读页面对错误详情脱敏，原始失败诊断只向管理员显示。错误响应可能为文本，调用者不应假设所有响应都是 JSON。POST /login 接收表单而非 JSON。

## 可靠性及历史查询补充

新版 Agent 使用 GET /agent/sync 领取 Snapshot（Tasks、Revision、Expires），POST /agent/ack 上报已应用版本、Running、Queued、Dropped、Skipped。结果携带 Execution、Revision、SampledAt，重复执行 ID 幂等确认，超出保留期结果确认丢弃，原时间晚于中心 5 分钟拒绝。

GET /history/search 与 GET /history/options 对只读账号开放。查询需 start/end，返回 Items、More、Total、Success、AverageMS、MaxMS、Trend。CSV 仅导出当前页。每次查询有 12 秒超时，不提供无边界全表导出。

GET/POST /admin/maintenance 管理静默 / 维护。创建字段 Node、Target（空表示全部）、Start、End（RFC3339）、Reason；传 ID 取消。维护期间通知状态可能为 suppressed。
