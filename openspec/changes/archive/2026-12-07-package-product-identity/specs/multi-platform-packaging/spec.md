## MODIFIED Requirements

### Requirement: 多平台交叉编译打包脚本

项目 MUST 提供 `scripts/package.sh`，支持 `--linux`（amd64）、`--windows`（amd64）、默认本地平台三种目标，交叉编译后端（`CGO_ENABLED=0` + `-trimpath` + `-ldflags "-s -w"`）、构建前端与移动端、组装 `deploy/` 目录、生成压缩包。

产物名 MUST 使用产品名 `lfd-crm`：压缩包为 `lfd-crm-deploy-<platform>.tar.gz`（Unix）或 `lfd-crm-deploy-<platform>.zip`（Windows），包内后端二进制为 `lfd-crm`（Windows 为 `lfd-crm.exe`），启动脚本 MUST 调用该二进制名。

#### Scenario: 打包 Linux 部署包

- **WHEN** 执行 `scripts/package.sh --linux`
- **THEN** 产出 Linux amd64 二进制 `lfd-crm` + `deploy/` 目录 + `lfd-crm-deploy-linux.tar.gz`

#### Scenario: 打包 Windows 部署包

- **WHEN** 执行 `scripts/package.sh --windows`
- **THEN** 交叉编译 MUST 成功，产出 `lfd-crm.exe` + `deploy/` 目录 + `lfd-crm-deploy-windows.zip`

#### Scenario: 打包本地平台

- **WHEN** 执行 `scripts/package.sh`（无参数）
- **THEN** 按当前 `go env GOOS/GOARCH` 编译，产出本地平台的部署包 `lfd-crm-deploy-local.tar.gz`

## ADDED Requirements

### Requirement: 落盘前磁盘余量检查跨平台可用

文件存储落盘前的磁盘余量检查 MUST 在所有支持的打包目标平台上可编译并可用，不得依赖仅 Unix 提供的系统调用符号。

Unix 目标 MUST 使用 `syscall.Statfs` 读取可用空间；Windows 目标 MUST 使用 `golang.org/x/sys/windows.GetDiskFreeSpaceEx` 读取当前调用者可用空间。两端 MUST 使用同一阈值常量与同一错误语义（可用空间低于阈值时返回「存储空间不足」）。

#### Scenario: Windows 目标可编译

- **WHEN** 执行 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...`
- **THEN** 编译退出码为 0，无 `undefined: syscall.Statfs` 类错误

#### Scenario: 空间不足时拒绝落盘

- **WHEN** 存储根所在文件系统可用空间低于 `MinFreeBytes`
- **THEN** 保存文件返回「存储空间不足，请联系管理员」，磁盘不新增文件
