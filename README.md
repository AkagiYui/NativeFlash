# NativeFlash 0.3.0

用 [MyGo](https://github.com/egoist/mygo) 原生界面把磁盘镜像写入可移除介质。默认亮色，右上角月亮或太阳可切换外观，下次启动沿用上次选择。

## 选择版本

| 系统 | 发行包 | 运行条件 |
| --- | --- | --- |
| macOS 14 及以上 | NativeFlash-macOS-universal.zip | Apple 芯片和 Intel 通用，解压打开 NativeFlash.app。本地构建默认仅 ad-hoc 签名；对外发布需配置 Developer ID 签名与 Apple 公证 |
| Windows 10 / 11 | NativeFlash-windows-amd64.zip 或 NativeFlash-windows-arm64.zip | 解压运行 NativeFlash.exe。启动时请求 UAC 管理员权限，需要 Windows PowerShell 和 Storage 模块。未做 Authenticode 签名 |
| Linux 桌面 | NativeFlash-linux-amd64.tar.gz 或 NativeFlash-linux-arm64.tar.gz | GTK 4.14 及以上、系统 D-Bus、UDisks2、桌面授权代理和支持 diskseq 的 64 位内核。解压后用普通用户运行 ./NativeFlash |

Intel 或 AMD 的 64 位电脑选 amd64，ARM 电脑选 arm64。建议从系统软件源安装中文字体。Linux 使用原生 GTK 窗口，不依赖 WebKitGTK。不要在容器中给应用挂载宿主机设备来获取写盘权限。

## 烧录流程

1. 用「选择镜像」打开 IMG、RAW、BIN、ISO、GZ、XZ 或 Zstd（.zst、.zstd）文件。macOS 和 Linux 也可以尝试拖入文件。Windows 提权后资源管理器的拖入操作可能无效。三种压缩格式均应包含可直接写入的原始镜像，ISO 需要本身支持写盘启动。
2. 等待镜像准备结束。程序校验压缩流、检查镜像长度，在临时目录制作快照并计算 SHA-256。预留展开后的完整大小和至少 512 MiB 余量。把源文件、临时目录和备份放在目标盘之外。
3. 插入 TF 卡或 U 盘，点「选择目标」。请断开无关设备。只显示通过身份、总线和可移除性检查的整盘。固定磁盘、虚拟盘和无法识别的读卡器可能不会显示。换卡后重新刷新并选择目标。
4. 可选的「测试授权」会尝试卸载目标上的卷并获取读写权限，核对后立即关闭，**不会写入镜像**。请先保存文件并关闭正在访问该卡的程序。测试后可能需要重新插卡。
5. 点击「开始烧录」，核对设备名称、编号和容量。**「清空并写入」会覆盖分区和数据。** 确认后按系统提示授权，保持设备连接，等待同步和整段 SHA-256 回读。出现初始化、修复或格式化提示时取消或忽略。
6. macOS 会尝试自动弹出，失败时请手动弹出。Windows 和 Linux 在校验完成后通过系统安全移除设备。中途停止或失败后，重新写入并通过校验再使用。校验只能证明写入区域与镜像一致，不能证明镜像来源可信或可启动。

## 设备保护

- macOS 使用 diskutil 和 IOKit 核对物理介质，authopen 返回独占句柄，dd 只接收已打开的文件描述符。GUI 保持普通用户权限。
- Linux 使用 [UDisks2 OpenDevice](https://storaged.org/doc/udisks2-api/latest/gdbus-org.freedesktop.UDisks2.Block.html) 获取独占直接读写句柄。核对设备号、内核介质序列、只读状态、容量和扇区。仅自动卸载 /media、/run/media 或 /mnt 子目录中的单挂载卷。系统卷、活动交换分区和其他挂载位置会阻止操作。若设备未列出，请检查系统服务与读卡器，不要绕过筛选。
- Windows 通过固定的只读存储查询排除系统、引导、离线、只读和群集磁盘，检查设备 GUID、介质变化计数和硬件报告的可移除标志。对发现的目标卷核对磁盘范围并使用 [FSCTL_LOCK_VOLUME](https://learn.microsoft.com/en-us/windows/win32/api/winioctl/ni-winioctl-fsctl_lock_volume) 锁定，锁定失败则停止。写入和回读期间保持卷锁。部分读卡器不提供全部标识，会被排除。
- Linux 和 Windows 的写入采用 4 MiB 分块，已完成的块计入进度。异常短写立即停止。请勿在写入过程中热插拔介质。

## 速度和时间

压缩镜像直接选择即可。XZ 字典和 Zstd 解码窗口上限均为 128 MiB。准备阶段会先解压到私有临时快照，前置检查失败时不会开始烧录。请勿选择 tar.xz 或 tar.zst 等归档包。

准备镜像时单独计时，显示源文件读取速度。GZ、XZ、Zstd 的进度以压缩文件大小计算，写入和回读以展开后的镜像大小计算。

点击「清空并写入」后，已用时间从零开始，持续到任务结束，包含系统授权、卸载、写入、同步和回读。进度条和百分比表示当前阶段，切换到第 2 阶段时回读从零开始。

- 速度在采样约 1 秒后显示，按最近约 5 秒的字节进度估算。macOS 写入中会扣除 dd 可能仍在处理的一个数据块，实际落盘速度还会受设备缓存影响。
- 写入采样满 2 秒后开始估时。每隔至少 1 秒根据新进度修正一次预计完成时间，用 6 秒时间常数做指数平滑并限制单次改变量。速度持续变化时，预计耗时会逐渐跟进。
- 底栏的阶段、百分比、已处理容量、总容量和预计总耗时分列显示，数字等宽。
- 写入时预计剩余时间包括未写完的部分和整次回读。回读开始前暂按平均写速估算读速，开始后改用实测读速。底栏预计总耗时为已用时间加预计剩余时间。未发生的同步和弹出耗时无法提前预测。
- 等待授权、同步和弹出时只计时。连续 5 秒无字节进展时显示「等待数据」，暂停给出预计时间，恢复后重新采样。完成后显示两段平均速度和实际总耗时，平均写速包含同步时间。
- 时间格式为分、秒，满一小时后显示时、分、秒。请以校验和弹出结果判断能否拔卡。

## macOS 遇到 operation not permitted 时

旧版后台写入组件即使已通过管理员认证，也可能被 macOS 拒绝访问可移动宗卷。请关闭旧版，检查窗口顶部的版本号。若卡已经卸载且没有程序在用，可重新插卡，让 macOS 识别可挂载的分区。设备编号在重连后可能变化。

选择目标后可以先点右下角「测试授权」，无需选择镜像。确认后程序会卸载目标上的宗卷，使用正式烧录的参数请求打开原始设备，核对身份并立即关闭句柄。测试不运行 dd，不写入镜像，不自动开始烧录。测试后宗卷保持卸载，如需在访达里查看，请重新插卡。测试通过仅表示本次可以打开设备。

如果 macOS 询问是否允许访问可移动存储，请确认请求来自本次操作再选择「允许」。如果曾拒绝，可在[系统设置 → 通用 → 储存空间](https://support.apple.com/en-sg/guide/mac-help/mchl6f613f75/mac)查看外置存储访问权限，部分版本在[隐私与安全 → 文件和文件夹](https://support.apple.com/zh-cn/guide/mac-help/mchld5a35146/mac)中显示。修改后退出并重新打开应用，重新核对目标。若测试失败，请保留完整错误信息。

## 构建和测试

使用 Go 1.27.3 或兼容版本，在源码目录运行以下命令。

```sh
go mod download
go test ./...
go vet ./...
```

- 在安装 Xcode Command Line Tools 的 Mac 上运行 `./build.sh`，生成通用应用包；默认执行本地 ad-hoc 签名。
- 如需对外发布（Apple Developer ID 签名 + 公证），设置环境变量 `SIGN_IDENTITY`（例如 `Developer ID Application: Your Name (TEAMID)`）和 `NOTARY_PROFILE`（通过 `xcrun notarytool store-credentials` 预先保存的钥匙串配置名）后运行 `./build.sh`，脚本会自动开启 Hardened Runtime、完成公证、装订票据（staple）并生成可分发的通用压缩包。
- 在 macOS 或 Linux 上使用 Bash、zip、tar 运行 `./build-cross.sh`，生成两种架构的 Windows 和 Linux 包。Windows 图标和 UAC 清单由构建脚本嵌入，直接 go build 不包含这些资源。
- 两个脚本默认输出到 `./dist/`，也可以将空输出目录作为第一个参数。

普通测试只写临时文件。可选的真实镜像文件测试同样不会写入设备。

```sh
NATIVEFLASH_TEST_IMAGE=/path/to/sample-os.img.gz go test -v -count=1 -run TestSystemImage ./internal/flash
```

设置 NATIVEFLASH_TEST_LIST=1 可只读枚举候选设备。macOS 还提供 NATIVEFLASH_TEST_AUTHOPEN=1 临时文件授权测试与 NATIVEFLASH_TEST_RAM=1 独立虚拟内存盘测试。

## 压缩镜像与流式写入

0.3.0 会把压缩流分块解码到临时快照，完成整份解压后才允许用户写卡。选中同一镜像连续烧录多张卡时，可以复用准备好的快照。在临时空间不足时会提示用户，不会自动切换到边解压边写卡。解码错误和压缩包截断会在写入前被发现。格式自身的校验能力取决于压缩参数，来源可信性仍需对照发布方 SHA-256。只支持直接压缩的磁盘镜像，名称为 .tar.gz、.tar.xz、.tar.zst、.tar.zstd 的多层归档会被拒绝。

作为对照，balenaEtcher [桌面端默认设置](https://github.com/balena-io/etcher/blob/master/lib/gui/app/models/settings.ts)开启预解压和自动块映射，[写入进程](https://github.com/balena-io/etcher/blob/master/lib/util/child-writer.ts)将偏好传给 SDK。[SDK 10.0.0](https://github.com/balena-io-modules/etcher-sdk/blob/v10.0.0/lib/multi-write.ts) 独立调用默认关闭预解压。正常压缩镜像路径会检查偏好、内层文件类型、展开大小及临时空间。满足条件时可通过临时文件获得随机读取能力，以便解析受支持的分区和跳过空闲块。否则可以从压缩源顺序解码，减少本机临时空间需求。源文件最后部分若损坏，流式写入可能在部分目标已被覆盖后才发现。

## 验证范围

0.3.0 的测试覆盖 XZ、Zstd 的单流、多流、大小写扩展名、截断、损坏、非扇区对齐及 TAR 后缀检测。文件写入测试仅在普通临时文件上执行。本版没有在实体盘、Windows 或 Intel Mac 上实测。


0.2.0 已在 Apple 芯片 Mac 和 Linux ARM64 容器中测试文件写入、回读、异常数据和界面。Linux 窗口已在 Xvfb 虚拟显示器启动。Windows 设备筛选逻辑使用模拟数据验证。Windows、Intel Mac 和 Linux x86-64 未做对应系统的运行验证。三个系统均未用本版对实体盘进行烧录，系统授权、卷锁和不同读卡器的兼容性仍需实机确认。

0.1.5 修复了应用图标的白边。每次测试和打包时都会检查七种尺寸的图标，确保四条外边完全透明、图标中心不透明。

0.1.4 测试了亮色默认值、两种外观之间的切换、偏好保存与重新加载、无效设置回退，以及模拟写入期间的任务状态。

0.1.3 使用模拟数据测试了速度变化、倒计时、停顿与恢复，以及进度位数、容量单位和小时数切换时的底栏坐标。常规测试只在临时文件上读写。

0.1.2 使用约 2 GiB 压缩系统镜像，在临时普通文件上验证了解压、写入、同步、SHA-256 回读和单字节篡改检测。

测试覆盖速度采样窗口、暂停估算、分阶段计时、进度顺序和完成统计。界面通过 MyGo 内存渲染和模拟点击验证。此版本未用实体 TF 卡实测，预览图数据为模拟值。

## 许可证

本项目以 [MIT License](LICENSE) 开源。NativeFlash 为独立开发项目，与 balena.io / balenaEtcher 无任何隶属或背书关系。
