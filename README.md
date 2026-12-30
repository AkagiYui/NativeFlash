# NativeFlash

基于 Go 与 [MyGo](https://github.com/egoist/mygo) 构建的跨平台原生磁盘镜像烧录工具，无需 Electron 或 WebView。

![NativeFlash](docs/screenshot.png)

## 特性

- **原生轻量**：单二进制交付，无浏览器内核开销，支持亮色 / 暗色外观切换。
- **开箱即用的镜像支持**：支持 `IMG`、`RAW`、`BIN`、`ISO` 以及 `GZ`、`XZ`、`Zstd`（`.zst` / `.zstd`）压缩镜像，写入前自动完整性校验并生成临时快照。
- **设备安全保护**：严格过滤系统盘、固定磁盘与虚拟盘，仅列出可写的可移除介质（TF 卡 / U 盘）。
  - **macOS**：`diskutil` + IOKit 核对介质，通过 `authopen` 获取独占句柄写入，GUI 保持普通用户权限。
  - **Linux**：通过 UDisks2 `OpenDevice` 获取独占读写句柄。
  - **Windows**：查询硬件可移除属性并持有 `FSCTL_LOCK_VOLUME` 卷锁。
- **整段回读校验**：写入并同步缓存后，自动进行整段 SHA-256 回读验证与安全弹出。

## 平台要求

| 平台 | 要求 |
| --- | --- |
| macOS | macOS 14+（Apple Silicon / Intel 通用包） |
| Windows | Windows 10 / 11（amd64 / arm64，启动时请求 UAC 管理员权限） |
| Linux | GTK 4.14+、D-Bus、UDisks2、桌面授权代理与 64 位内核（amd64 / arm64） |

## 构建与测试

需要 Go 1.27.3 或兼容版本：

```sh
go test ./...
go vet ./...

# 构建 macOS 通用应用包（输出至 ./dist/）
./build.sh

# 交叉构建 Windows 与 Linux 发行包（输出至 ./dist/）
./build-cross.sh
```

> **macOS 公证发布**：运行 `./build.sh` 时传入 `SIGN_IDENTITY`（Developer ID 证书名）与 `NOTARY_PROFILE`（`xcrun notarytool` 钥匙串配置名），即可自动完成 Hardened Runtime 签名、Apple 公证与票据装订。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。NativeFlash 为独立开发项目，与 balena.io / balenaEtcher 无任何隶属或背书关系。
