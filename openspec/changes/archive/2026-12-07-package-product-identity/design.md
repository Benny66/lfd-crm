## Context

项目由脚手架 `admin-scaffold` 演化而来，未跑过 `scripts/init.sh` 的改名流程，因此 `package.sh` 里仍保留 `base-backend` 字面量。`init.sh` 的 `transform()` 会把 `base-backend-deploy` 与裸 `base-backend` 替换成项目名，说明「产物名 = 项目名」本就是脚手架的设计意图，本次只是把该意图在已定名项目上落地。

Windows 打不出来是因为 `LocalStore.freeBytes` 直接用了 `syscall.Statfs`。该方法属 Unix 专有，`GOOS=windows` 时符号不存在。

## Goals / Non-Goals

**Goals:**

- 交付物（压缩包名、二进制名、启动脚本）与产品身份一致
- Windows 目标打包链路真正跑通，而不是规格上声称支持
- 磁盘余量检查在两个平台语义一致（同阈值、同错误）

**Non-Goals:**

- 不改 Go module 名 `base-backend`、npm 包名：内部标识，与交付物无关，改动面远大于收益
- 不动 `scripts/init.sh`：它需要保留脚手架占位符才能给新项目改名
- 不改数据库名、环境变量前缀、JWT Issuer：同属内部标识

## Decisions

1. **按 `init.sh` 的同一规则改名**，而不是另造命名：保持「脚手架生成 → 项目定名」的可推导性，后来者不会疑惑为什么脚本里两套命名。
2. **平台实现拆文件而非运行时分支**：`disk_unix.go`（`//go:build !windows`）与 `disk_windows.go`（`//go:build windows`），沿用 Go 的条件编译惯例，避免 `runtime.GOOS` 分支里出现编译不过的符号。
3. **Windows 用 `GetDiskFreeSpaceEx` 而非跳过检查**：跳过会让 Windows 端失去 500MB 余量保护，等于用平台差异换功能缺失。
4. **`golang.org/x/sys` 升为直接依赖并登记 `deps.yaml`**：它原本就以 indirect 存在，`go mod tidy` 后自然转正；项目依赖护栏要求直接依赖必须登记，缺登记会让 `make test` 变红。
5. **压缩包名同时带平台后缀**：`lfd-crm-deploy-linux/windows/local`，三个平台的产物可共存于同一 Release 而不互相覆盖。

## Risks / Trade-offs

- 旧部署环境的二进制名变了（`base-backend` → `lfd-crm`），已有的 systemd / 脚本引用需同步；本次是首次对外发布，无存量用户，风险可接受。
- Windows 分支的 `GetDiskFreeSpaceEx` 无法在 macOS 上运行验证，只能保证编译通过与签名正确；实机行为待 Windows 用户首次部署确认（已列入待人工确认项）。
- 归档合并会改写主规格 `multi-platform-packaging` 的两条产物名断言，`wbspec archive` 自带备份与对账单，可回溯。
