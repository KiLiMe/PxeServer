# PxeServer

手写 DHCP / ProxyDHCP + TFTP + HTTP 的 PXE 服务端，提供 Viva 原生桌面端与 CLI 入口，Windows / Linux 同源。

## 快速启动

```pwsh
go run ./cmd/pxed -selftest      # 1. 协议自检
go run .                         # 2. 启动桌面端
pwsh ./Scripts/build.ps1 -Test   # 3. 测试并构建 PxeServer.exe
```

```bash
./Scripts/build.sh -t            # Linux：测试并出 build/linux-<arch>/pxeserver（不需要 PowerShell）
./Scripts/build.sh -p            # Linux 发行物：tar.gz / deb / rpm / PKGBUILD（viva package）
./Scripts/build.sh -i            # 出可执行文件并装到本机：~/.local/opt/pxeserver + 菜单项（顺带 setcap）
```

| 文档 | 内容 |
| --- | --- |
| [运行与实测](docs/getting-started.md) | Linux 网卡与启动目录选择、命令行启动检查与 PXE 实测 |

## 依赖环境

| 依赖 | 版本 |
| --- | --- |
| 系统 | Windows 10+ / Linux（amd64；X11/XCB 或 GTK3 桌面库 + Pango / Cairo，Vulkan 可选） |
| Go | 1.27.3 |
| github.com/vivaui/viva | v0.7.2（`replace` 到 KiLiMe/viva fork） |
| github.com/kdomanski/iso9660 | v0.4.0 |
| github.com/pin/tftp/v3 | v3.2.0 |
| golang.org/x/sys | v0.50.0 |
| PowerShell（构建脚本） | 7+（仅 Windows 构建 / CI 需要） |

## 许可

MIT License，见 [LICENSE](LICENSE)。
