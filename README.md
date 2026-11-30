# PxeServer

手写 DHCP / ProxyDHCP + TFTP + HTTP 的 PXE 服务端，提供 mygo 原生桌面端与 CLI 入口，Windows / Linux 同源。

## 快速启动

```pwsh
go run ./cmd/pxed -selftest      # 1. 协议自检
go run .                         # 2. 启动桌面端
pwsh ./Scripts/build.ps1 -Test   # 3. 测试并构建 PxeServer.exe
```

```bash
./Scripts/build.sh -t            # Linux：测试并出 App / deb / rpm / PKGBUILD / tar.gz（不需要 PowerShell）
./Scripts/build.sh -i            # 出 App 并装到本机：~/.local/opt/pxeserver + 菜单项（顺带 setcap）
```

| 文档 | 内容 |
| --- | --- |
| [运行与实测](docs/getting-started.md) | Linux 网卡与启动目录选择、命令行启动检查与 PXE 实测 |

## 依赖环境

| 依赖 | 版本 |
| --- | --- |
| 系统 | Windows 10+ / Linux（amd64，GTK3 + WebKitGTK） |
| Go | 1.27.3 |
| github.com/egoist/mygo | v0.9.2 |
| github.com/kdomanski/iso9660 | v0.4.0 |
| github.com/pin/tftp/v3 | v3.2.0 |
| golang.org/x/sys | v0.50.0 |
| PowerShell（构建脚本） | 7+（仅 Windows 构建 / CI 需要） |

## 许可

MIT License，见 [LICENSE](LICENSE)。