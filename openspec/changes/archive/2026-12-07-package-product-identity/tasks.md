## 1. 打包产物改名

- [x] 1.1 `scripts/package.sh`：`BINARY_NAME` 改为 `lfd-crm` / `lfd-crm.exe`，`ARCHIVE_NAME` 改为 `lfd-crm-deploy-<platform>`
- [x] 1.2 `scripts/package.sh`：`start.sh` 与 `start.bat` 内的启动命令同步为新二进制名，头部注释与收尾提示同步
- [x] 1.3 `docs/配置体系.md`：部署目录树的二进制名与压缩包名同步

## 2. Windows 打包可行性

- [x] 2.1 `backend/internal/storage`：`freeBytes` 从 `store.go` 拆到 `disk_unix.go`（`!windows`）
- [x] 2.2 新增 `disk_windows.go`：用 `windows.GetDiskFreeSpaceEx` 返回调用者可用空间
- [x] 2.3 `golang.org/x/sys` 升为直接依赖，`deps.yaml` 登记并附理由

## 3. 验证

- [x] 3.1 `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` 退出码 0
- [x] 3.2 `make test` / `make lint` / `backend/scripts/smoke.sh` 均退出码 0
- [x] 3.3 三平台打包：`lfd-crm-deploy-linux.tar.gz`、`lfd-crm-deploy-windows.zip`、`lfd-crm-deploy-local.tar.gz` 全部产出
- [x] 3.4 本地包解压实测：首页 200、`/static/logo-lfd-lockup.png` 200 且 `image/png`、`admin/admin123` 登录成功返回权限集
