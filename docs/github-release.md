# GitHub 发布准备

## 仓库简介

中文 Description 可直接填写下面这句。

> 轻量级分布式网络与服务探测平台，支持多节点拓扑、历史查询、多数据库健康检查与异常通知，适合私有化部署。

英文 Description 可直接填写下面这句。

> Distributed network and service probing with topology views, searchable history, database health checks and alerts for private infrastructure.

建议 Topics 如下。

~~~text
monitoring uptime network-monitoring distributed-monitoring golang postgresql self-hosted healthcheck observability
~~~

仓库名称建议 probepilot。Website 可在项目文档站实际存在后填写，当前不设置虚构地址。

## 上传范围

提交源代码、go.mod / go.sum、文档、示例配置、部署模板、构建脚本及 GitHub 模板。不要提交 .test、运行配置、身份文件、.env、数据库备份、日志或二进制产物。

.gitignore 已排除本地数据和 docs 根目录的开发截图。README 图片使用 docs/assets/overview.png，该图由脱敏示例数据生成。

建议首次提交前查看 git status --short、git diff --cached 和 git ls-files。示例中的 CHANGE_ME 属于占位符，生产凭证不应出现在示例中。此文档不包含真实仓库 URL 或自动上传命令。

## 发布包

Linux 根目录执行 sh scripts/build-release.sh，Windows 使用 ./scripts/build-release.ps1。

将 deploy/releases 中的三个 Agent 程序作为 GitHub Release 附件上传，不提交到 Git 源码。程序也可运行 Server；Agent 下载 / 升级依赖其同级 releases 目录。

发布时额外生成 SHA-256 校验值，附上对应源码标签、操作系统和架构。不要宣称已经完成未执行的容器或数据库验收。

仓库当前无正式版本标签。本地界面采用构建哈希显示版本，首个预览发布的命名由维护者确定。

## 发布前仍需维护者决定

- 许可证已确定为 MIT，LICENSE 已包含。版权声明使用 2026 ProbePilot contributors，维护者可在发布前核对权利人名称。
- 正式 GitHub 仓库地址已确定为 https://github.com/iyunw/ProbePilot，README 已补充 clone 链接和 CI 徽章。
- 私密安全报告渠道。确定后更新 SECURITY.md。
- 首个预览版本标签、发布说明及实际通过验收的平台。

## 验证记录

文档链接、Markdown 代码围栏、部署 YAML、Windows / Linux 三平台构建、Go 测试与 go vet 已在开发环境检查。远端 GitHub Actions 尚未执行。具体实机范围以 acceptance.md 为准。
