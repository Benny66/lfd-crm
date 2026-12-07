# multi-platform-packaging Specification

## Purpose
TBD - created by archiving change add-multi-platform-packaging. Update Purpose after archive.

## Requirements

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

### Requirement: 部署包组装

打包脚本 MUST 组装 `deploy/` 目录，包含：后端二进制、`dist/`（前端）、`dist-mobile/`（移动端）、`static/`（品牌静态资源，拷贝自 `backend/static/`）、`config.yaml`（从 example 复制并强制 release）、启动脚本（start.sh / start.bat）。

#### Scenario: 部署目录结构完整

- **WHEN** 打包完成
- **THEN** `deploy/` 下存在后端二进制、dist、dist-mobile、static、config.yaml、启动脚本，缺一不可

#### Scenario: 配置为 release 模式

- **WHEN** 生成的 `deploy/config.yaml`
- **THEN** 其 `server.mode` 为 `release`，而非开发默认的 `debug`

#### Scenario: 品牌资源随包部署可访问

- **WHEN** 打包后在 `deploy/` 下启动后端，请求 `/static/logo.png`
- **THEN** 返回 `deploy/static/logo.png`（200），品牌资源不因部署而 404

### Requirement: 剥离业务专属内容

打包脚本 MUST NOT 包含 license 授权逻辑、品牌编译期替换、HTTPS 证书脚本、tutorial 指南、写死的默认密钥。

#### Scenario: 无 license 注入

- **WHEN** 交叉编译后端
- **THEN** ldflags 仅含 `-s -w`，无 `-X .../license.*` 注入，无 trial/paid 分支

#### Scenario: 不写死密钥

- **WHEN** 生成启动脚本
- **THEN** 启动脚本不包含写死的 JWT 密钥，密钥由 config.yaml 的 `jwt.secret` 控制

### Requirement: 单一入口命令

`Makefile` MUST 提供 `package` 目标，透传 `--linux`/`--windows` 参数，使打包无需记忆脚本路径。

#### Scenario: 通过 make 打包

- **WHEN** 执行 `make package --linux`（或等价参数透传）
- **THEN** 等价于执行 `scripts/package.sh --linux`

### Requirement: 产物不入版本库

`.gitignore` MUST 忽略 `deploy/` 目录与 `*.tar.gz`/`*.zip` 打包产物。

#### Scenario: 打包产物不被提交

- **WHEN** 打包完成后 `git status`
- **THEN** `deploy/` 与压缩包不出现在未跟踪文件列表

### Requirement: 移动端产物按 /m/ 子路径构建

`dist-mobile/` 移动端构建产物 MUST 以 `/m/` 作为资源 base（`vite build` 的 `base: '/m/'`），使产出的 `index.html` 引用的 JS/CSS 等静态资源以 `/m/assets/*` 前缀呈现，能被后端 `/m/` 子路径托管完整加载。

#### Scenario: 产物资源路径带 /m/ 前缀

- **WHEN** 执行移动端生产构建
- **THEN** `mobile/dist/index.html` 引用的 `script`/`link` 资源 URL 以 `/m/assets/` 开头（而非 `/assets/`）

#### Scenario: 打包部署后移动端可完整渲染

- **WHEN** 使用 `make package` 打包并在 `deploy/` 下启动后端，浏览器访问 `/m/`
- **THEN** 页面返回 200 且其引用的 JS/CSS 资源均能正常加载（非桌面 HTML 回退、非 404），移动端页面可渲染并完成登录

### Requirement: 落盘前磁盘余量检查跨平台可用

文件存储落盘前的磁盘余量检查 MUST 在所有支持的打包目标平台上可编译并可用，不得依赖仅 Unix 提供的系统调用符号。

Unix 目标 MUST 使用 `syscall.Statfs` 读取可用空间；Windows 目标 MUST 使用 `golang.org/x/sys/windows.GetDiskFreeSpaceEx` 读取当前调用者可用空间。两端 MUST 使用同一阈值常量与同一错误语义（可用空间低于阈值时返回「存储空间不足」）。

#### Scenario: Windows 目标可编译

- **WHEN** 执行 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...`
- **THEN** 编译退出码为 0，无 `undefined: syscall.Statfs` 类错误

#### Scenario: 空间不足时拒绝落盘

- **WHEN** 存储根所在文件系统可用空间低于 `MinFreeBytes`
- **THEN** 保存文件返回「存储空间不足，请联系管理员」，磁盘不新增文件
