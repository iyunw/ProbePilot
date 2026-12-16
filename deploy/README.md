# 部署入口

完整操作见 [快捷部署](../docs/deployment.md)，环境变量见 [配置参考](../docs/configuration.md)。

首次使用先执行仓库根目录 scripts/build-release.sh 或 scripts/build-release.ps1，创建 releases。随后复制 .env.example 为 .env，修改密码，再执行 docker compose up -d --build。

首次配置目录、数据库均持久化。默认绑定宿主机所有网卡的 8090 端口，数据库不映射端口。systemd、Kubernetes 配套文件在对应子目录。容器 / systemd / K8s 尚未实机验证。

服务端业务配置统一存 PG。config 卷 / PVC 仅为保留旧 server.json 的首次自动导入而保留；更新时不要先删旧卷。完成迁移后重新备份数据库，旧版 dump 不能替代旧配置文件。
