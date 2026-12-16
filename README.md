<div align="center">

# ProbePilot

**多节点网络与服务探测，一眼看清异常路径。**

Go · PostgreSQL · 私有化部署

[![CI](https://github.com/iyunw/ProbePilot/actions/workflows/ci.yml/badge.svg)](https://github.com/iyunw/ProbePilot/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[快速部署](docs/deployment.md) · [使用手册](docs/user-guide.md) · [文档中心](docs/README.md) · [English](README.en.md)

</div>

![ProbePilot 监控界面，使用示例数据](docs/assets/overview.png)

ProbePilot 从不同网络位置主动检查服务，通过拓扑图、网络矩阵和历史记录，帮助定位服务故障、局部链路异常和节点失联。Agent 主动连接中心，适合内网、跨云和跨机房部署。

> 当前为开发预览版本。建议先在测试环境验证，部署验证范围见 [验收说明](docs/acceptance.md)。

## 能做什么

| 能力 | 说明 |
|---|---|
| 多节点探测 | ICMP、TCP、HTTP(S)、PostgreSQL、Redis、MySQL、ClickHouse、MongoDB |
| 应用层检查 | HTTP 方法与内容断言，数据库只读 / 读写及预期状态校验 |
| 路径定位 | 拓扑联动高亮、来源与目标矩阵、节点在线状态 |
| 历史分析 | 时间与路径筛选、分页、趋势、当前页 CSV 导出 |
| 统一管理 | 自动注册、批量任务、跨节点复制、独立保存与下发、应用版本确认 |
| 可靠执行 | 磁盘任务缓存、结果补传、幂等入库、并发限制 |
| 异常通知 | Webhook、飞书、钉钉、企微、Telegram，恢复、重复提醒、合并与维护静默 |
| 私有化运行 | 管理员 / 只读账号、会话登录、样本保留期限与自动清理 |

## 快速开始

获取源码后进入项目目录。

~~~bash
git clone https://github.com/iyunw/ProbePilot.git
cd ProbePilot
~~~

需要 Go 1.24+、Docker Engine 和 Docker Compose 插件。在源码根目录执行。

~~~bash
# 构建可下载的 Linux / Windows Agent
sh scripts/build-release.sh

# 配置初始管理员及数据库密码
cp deploy/.env.example deploy/.env
# 编辑 deploy/.env，替换 POSTGRES_PASSWORD 和 ADMIN_PASSWORD

# 启动 Server 与 PostgreSQL
cd deploy
docker compose up -d --build
~~~

默认监听所有网卡的 8090 端口。部署完成后访问 http://服务器IP:8090，使用 admin 和部署时配置的 ADMIN_PASSWORD 登录。防火墙或安全组需允许客户端访问 TCP 8090。

0.0.0.0 是监听地址，浏览器和 Agent 应填写实际可访问的服务器 IP 或域名。

接下来，在管理中心添加 Agent 可访问的服务端地址，注册节点，创建目标，再保存并下发任务。远程 Agent 通过私网 / VPN 和 HTTPS 入口接入。

Windows 构建、纯二进制、Docker、systemd、Kubernetes 及六种 Agent 安装方式见 [完整部署指南](docs/deployment.md)。当前不提供预先发布的官方镜像或虚构的二进制下载链接。

已部署用户请参考 [更新步骤](docs/operations.md#更新已有部署)，更新前先备份数据库（从旧版升级还需保留原 server.json）。

## 怎么工作

~~~mermaid
flowchart LR
    User[管理与监控页面] --> Server[ProbePilot Server]
    AgentA[机房 A Agent] -->|领取任务 / 上报结果| Server
    AgentB[云环境 B Agent] -->|领取任务 / 上报结果| Server
    AgentA --> Target[被探测服务]
    AgentB --> Target
    Server --> PG[(PostgreSQL)]
    Server --> Notify[通知渠道]
~~~

Server 和 Agent 共用一个 Go 程序，前端内嵌，运行时无需 Node.js。中心将所有业务配置、任务、草稿与历史数据持久保存到 PostgreSQL，一份 PG 备份即可恢复服务端业务状态；旧 server.json 首次升级自动导入。环境变量与 Agent 身份文件另行保管。

## 文档

| 开始使用 | 深入了解 |
|---|---|
| [部署指南](docs/deployment.md) | [系统架构](docs/architecture.md) |
| [操作手册](docs/user-guide.md) | [接口概览](docs/api.md) |
| [配置参考](docs/configuration.md) | [安全说明](SECURITY.md) |
| [运维与排障](docs/operations.md) | [贡献指南](CONTRIBUTING.md) |
| [Agent 升级](docs/agent-upgrade.md) | [验收范围](docs/acceptance.md) |

完整索引见 [文档中心](docs/README.md)，功能变更见 [CHANGELOG](CHANGELOG.md)。

## 当前限制

- 单中心运行，尚无高可用；原始历史表未分区和降采样，需按实际规模压测。
- 数据库连接串、节点令牌和通知密钥尚未加密存储，适合受控内网 / VPN 部署。
- Agent 缓存任务租约为 1 小时，结果队列上限为 10000 条或约 100 MB；满后丢弃新结果。
- 面板升级适用于直接运行的 Agent，无自动回滚；容器通过镜像更新。
- 本地 Windows / PostgreSQL 已完成部分端到端验证；其他数据库、容器与集群验证范围以验收文档为准。

## 贡献与许可

欢迎提交可复现的问题和改进建议。提交前请阅读 [贡献指南](CONTRIBUTING.md)，安全问题参考 [安全说明](SECURITY.md)。

本项目采用 [MIT License](LICENSE)，允许商业使用、修改和分发，分发时需保留版权及许可声明。
