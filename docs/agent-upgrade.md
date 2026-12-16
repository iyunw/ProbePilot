# Agent 面板升级（开发版）

在来源管理点击“升级”。节点每 15 秒检查指令，按自身平台下载程序并校验 SHA-256。旧版本 Agent 首次需手动替换为支持升级的版本。

支持 Linux amd64、arm64 与 Windows amd64。Linux 替换可执行文件并 exec 保持 PID，Windows 启动版本化程序并退出旧进程。需对程序目录有写权限。Windows 手动运行者下次应从升级后的版本化程序启动，原启动路径未被替换。容器部署通过更新镜像升级，不使用此按钮。

服务端发布包放在当前服务可执行文件同级 releases 目录：
- probepilot-linux-amd64
- probepilot-linux-arm64
- probepilot-windows-amd64.exe

升级包通过节点凭证认证下载，校验值由已信任的 Server 返回。跨网请使用 HTTPS。当前未实现独立发布签名、启动失败自动回滚、分批发布和健康检查。升级时可能中断正在进行的采样。
