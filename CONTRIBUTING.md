# 贡献指南

需要 Windows 或 Linux、Go 1.24+。前端无需 npm。获取源码后执行以下命令。

~~~bash
go mod download
go test -buildvcs=false ./...
go vet ./...
go build -buildvcs=false -o probepilot .
~~~

Windows 将输出名改为 probepilot.exe。没有 TEST_DB 时，依赖真实 PG 的测试跳过，不能宣称完成集成验收。设置 TEST_DB 指向专用测试库，勿使用生产库；测试可能创建角色、探测表或改变测试连接结构。

~~~bash
export TEST_DB='postgres://testuser:testpassword@127.0.0.1:5432/postgres?sslmode=disable'
go test -buildvcs=false -v ./...
~~~

部分 PG 权限测试使用 postgres 数据库和创建角色权限，建议专用一次性 PG 环境。协议状态分支、HTTP / 通知适配使用模拟服务测试不代表真实数据库全覆盖。

修改后运行 gofmt（Windows PowerShell 不展开 *.go 时使用 Get-ChildItem 的 FullName），再执行测试。涉及角色时验证非管理员直接请求接口，不能只隐藏按钮。涉及任务时验证草稿与已发布配置隔离，涉及通知时使用模拟接收器避免外发。

贡献请说明问题、变更行为、验证方法与限制。不要提交开发机配置、备份或截图中的秘密。项目采用 [MIT License](LICENSE)。仓库地址为 https://github.com/iyunw/ProbePilot，问题和建议可通过仓库 Issues 提交。
