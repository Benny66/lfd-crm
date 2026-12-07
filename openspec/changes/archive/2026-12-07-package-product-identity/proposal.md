## Why

交付出去的东西还在叫脚手架的名字。`scripts/package.sh` 产出的压缩包是 `base-backend-deploy-*.tar.gz`、二进制是 `base-backend`，客户解压后第一眼看到的不是产品名 `LFD CRM`，与已完成的品牌与文案适配不一致。

同时 Windows 目标实际打不出来：`internal/storage/store.go` 用 `syscall.Statfs` 查磁盘余量，该符号只在 Unix 存在，`--windows` 交叉编译在编译阶段就失败。规格声称支持三平台，但 Windows 一直是未验证路径。

## What Changes

- 打包产物名与二进制名改为产品名：压缩包 `lfd-crm-deploy-<platform>.{tar.gz,zip}`，二进制 `lfd-crm` / `lfd-crm.exe`，启动脚本随二进制名同步。
- 磁盘余量查询按平台拆分实现：Unix 用 `syscall.Statfs`，Windows 用 `golang.org/x/sys/windows.GetDiskFreeSpaceEx`，Windows 目标恢复可编译。
- `golang.org/x/sys` 由间接依赖升为直接依赖并登记到 `deps.yaml`。
- `docs/配置体系.md` 的产物名与二进制名同步。

## Capabilities

### New Capabilities

无。

### Modified Capabilities

- `multi-platform-packaging`: 打包产物统一使用产品名 `lfd-crm`；Windows 目标 MUST 能完成编译与打包。

## Impact

- 代码：`scripts/package.sh`、`backend/internal/storage/store.go`、新增 `disk_unix.go` / `disk_windows.go`、`deps.yaml`、`backend/go.mod`
- 文档：`docs/配置体系.md`
- 兼容性：只改产物文件名与二进制文件名，部署结构与 `start.sh` / `start.bat` 的用法不变；已按旧名部署的环境需重命名二进制或直接改用新包。
- `scripts/init.sh` 保持原样：它是脚手架生成器的改名逻辑，靠 `base-backend` 字面量工作，不受本次影响。
