# 文档中心

首次使用建议按部署 → 配置 → 操作阅读。运维人员继续阅读备份恢复和故障排查，开发者阅读架构与接口。

## 安装与使用

| 文档 | 解决的问题 |
|---|---|
| [快捷部署](deployment.md) | Compose、Docker、Linux / Windows、systemd、Kubernetes 怎么部署 |
| [配置参考](configuration.md) | 环境变量、身份文件、持久化目录、缓存上限 |
| [操作手册](user-guide.md) | 注册节点、配置目标、保存下发、告警与历史怎么使用 |
| [运维手册](operations.md) | 备份、恢复、更新和常见故障 |
| [Agent 升级](agent-upgrade.md) | 支持哪些升级方式、程序包放在哪里 |

## 实现与验收

| 文档 | 内容 |
|---|---|
| [系统架构](architecture.md) | 组件职责、数据流、权限边界与存储 |
| [接口概览](api.md) | 管理、监控、Agent 和历史查询接口 |
| [验收说明](acceptance.md) | 已完成的测试和待实机执行的项目 |
| [安全说明](../SECURITY.md) | 凭证、网络和漏洞报告 |
| [贡献指南](../CONTRIBUTING.md) | 本地开发与提交 |
| [GitHub 发布准备](github-release.md) | 项目简介、Topics、发布包及待填写信息 |
| [变更记录](../CHANGELOG.md) | 未发布改动 |

## 文档约定

- 示例中的 user@server、registry.example.com、CHANGE_ME 必须替换。
- 示例密码仅用于隔离验收环境，不是项目默认生产密码。
- web/index.html 是旧模拟原型，实际运行页面由 Server 提供。
- [早期设计稿](design.md) 包含未实现规划，仅供讨论背景参考。
- 实际功能以操作、架构文档和代码为准，不把交叉编译或 YAML 检查描述为实机验收。

当前验证情况详见验收说明。项目采用 [MIT License](../LICENSE)。
