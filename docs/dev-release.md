# 开发、构建与发版

## 本地构建

Windows（或任意平台交叉构建，需要 PowerShell 7）：

默认只出「能直接跑」的那一份：Linux 是 `build/linux-<arch>/`（`pxeserver` + `.desktop` + 图标 + `.mygo-files`，与 wt-go 的 `build/linux-<arch>/` 同构），deb / rpm / PKGBUILD / install.sh / tar.gz 与 256/512 图标当场删掉。要发版产物才加 `-p` / `-Package`。

```pwsh
pwsh ./Scripts/build.ps1 -Test                          # go vet + go test，再出 build/PxeServer.exe
pwsh ./Scripts/build.ps1                                # 同上，不跑测试
pwsh ./Scripts/build.ps1 -Target linux                   # 交叉出 Linux 单文件 build/linux-<arch>/pxeserver
pwsh ./Scripts/build.ps1 -Target linux -Package -Version 0.2.0   # 发行物：App + deb / rpm / PKGBUILD + tar.gz
pwsh ./Scripts/build.ps1 -Target linux -Install           # 装到本机：~/.local/opt/pxeserver + 菜单项
```

Linux（**不需要 PowerShell**，`Scripts/build.sh` 是 `build.ps1 -Target linux` 的等价物，`-p` 对应 `-Package`）：

```bash
./Scripts/build.sh -t                 # go vet + go test，再出 build/linux-<arch>/ 的 App
./Scripts/build.sh                    # 同上，不跑测试
./Scripts/build.sh -p                 # 发行物：App / .desktop / 图标 / deb / rpm / PKGBUILD / tar.gz
./Scripts/build.sh -p -v 0.2.0-rc.1   # 临时改 mygo.json 版本号，包名与 metadata 跟着变，构建后还原
./Scripts/build.sh -p -a arm64        # 换目标架构（默认 go env GOARCH）
```

命令行版：`go build -o build/pxed ./cmd/pxed`（Windows 加 `.exe`）。

### 装到本机（`-i` / `--install` / `-Install`）

默认构建只管出目录，`-i` 顺便把它装成用户级应用，与 wt-go 的 `--install` 同一套思路（实现在 `Scripts/install-local.sh`，两个构建脚本都调它）：

- 目的地 `~/.local/opt/pxeserver/`：按 mygo 写的 `.mygo-files` 清单拷文件（清单说哪些就是哪些，不会与包里那一套走岔），先写 `.new` 再改名，正在跑也不会 `ETXTBSY`；菜单项 `~/.local/share/applications/pxeserver.desktop` 的 `Exec` / `Icon` 改写为绝对路径，随后 `update-desktop-database` 刷缓存。
- `~/.local/opt/pxeserver/config.json` 与 `PXE-server.log` 本来就在 exe 同目录，且不在清单里：升级时原样保留，不需要 wt-go 那样的 `data/`。
- 装完给二进制加 `CAP_NET_BIND_SERVICE`（`pkexec setcap`，仅在桌面会话里弹框；没有桌面、没有 `libcap` 或认证被取消都只打印一行 `sudo setcap ...`，不让安装失败——界面顶部的「一键授权」照样能补）。拷贝换了 inode，能力每次都会丢，所以每次装都重做。
- 命令行版 `pxed` 不在构建产物里：自己 `go build -o build/linux-<arch>/pxed ./cmd/pxed` 放进去，`-i` 会一并安装（与界面版共用同一份 `config.json`，只是不能同时运行）。
- `-i` 与 `-p` / `-Package` 互斥：一个装到用户目录，一个出包交给包管理器装到 `/opt`（能力由包里的 `postinst` / `%post` 授权）。`-i` 只认 Linux 目标。

- 默认（不带 `-p` / `-Package`）是开发构建：mygo 照旧出 App 目录，随后删掉包装与多尺寸图标，只留 `pxeserver`、`pxeserver.desktop`、`pxeserver.png` 和 `.mygo-files`——本机调试就只要这些。`-v` / `-Version` 只在发行构建里生效，单独给会被忽略并提示。发版与 CI 必须带 `-p`（`build.ps1` 是 `-Package`）。
- `build.ps1` 的 `-Target windows|linux`（默认 `windows`）与 `-Arch`（默认跟随 `go env GOARCH`）选择产物，两个平台都能从任意平台交叉构建；Windows 目标本来就只有 exe 一个文件，`-Package` 对它无影响。`build.sh` 只管 Linux：参数写错、版本号不是 `X.Y.Z` 开头都在干活前就报错退出，版本号改写由 `trap` 在退出时还原，构建失败也不留脏改动。
- 两个脚本的产物约定一致：全部落在 `build/`，Linux 在 `build/linux-<arch>/`，`release.yml` 直接取用。改一边的行为要同步另一边。
- Linux 发行构建（`-p`）一次产出：可执行文件 `pxeserver`、`pxeserver.desktop`、图标、`pxeserver_<版本>_amd64.deb`、`pxeserver-<版本>-1.x86_64.rpm`、`pxeserver-<版本>-linux-amd64.tar.gz`（内含 `install.sh`，解压后装到 `~/.local`）与 `PKGBUILD`。版本号里的 `-rc.1` 在 deb / rpm 里写成 `~rc.1`（包管理器认的排序写法），tar.gz 保持原样。
- **打包期授权**：两个脚本在 mygo 出包之后调 `Scripts/patch-packages.sh <产物目录>`，把「装完就 `setcap cap_net_bind_service=+ep /opt/pxeserver/pxeserver`」写进包：PKGBUILD 追加 `install=pxeserver.install`（`makepkg` 只认这个入口才会把脚本随包带上）与 `post_install`/`post_upgrade`，deb 注入 `DEBIAN/postinst`，rpm 按原包元数据重建 spec 后追加 `%post`。工具缺失（无 `dpkg-deb` / `rpmbuild`）就跳过并提示，注入失败会还原原包而不是让发布卡住；`release.yml` 的 Linux job 装 `rpm` 后全量注入，所以 `PKGBUILD` 之外那两种在 CI 完成。脚本里的 `|| true` 是有意的：文件系统不支持 xattr 时不能让安装失败，界面「一键授权」还能兜底。
- 图标（`build/appicon.png`）、exe 版本资源、PerMonitorV2 manifest 均由 `go tool mygo build` 写入；两个脚本都会先清理残留的 `rsrc_windows_*.syso`（Windows 传 `-skip-installer -skip-dmg`，Linux 传 `-skip-dmg`）。
- 升级 `mygo` 时需同步升级工具链依赖：`go get github.com/egoist/mygo@vX.Y.Z github.com/egoist/mygo/cmd/mygo@vX.Y.Z && go mod tidy`。
- 界面调试截图：`PxeServer.exe -capture screenshot.png`（启动约 2 秒后保存原生窗口并退出）。

## 本地调试接口

显式传入 `-debug-port <端口>` 启动，仅监听 `127.0.0.1`；不传或传 `0` 则不启动。实际地址写入 `config.json` 的 `runtime.debug_addr` 并显示在主页。

| 接口 | 作用 |
| --- | --- |
| `GET /status` | 运行状态 + 当前租约 |
| `GET /logs?n=200` | 最近 n 行日志 |
| `GET /config` | 当前生效配置 |
| `POST /start` `POST /stop` | 启动 / 停止全部服务 |
| `GET /selftest` | DHCP 报文编解码自检（不联网、不占端口） |
| `GET /decode?hex=…` | 解析十六进制 DHCP 报文 |
| `GET /tftp?file=menu.ipxe` | 用内置 TFTP 客户端下载文件，返回大小与 SHA-256 |
| `GET /http?path=/menu.ipxe&range=0-15` | 通过本机 HTTP 取文件，返回状态码与首字节 |
| `GET /interfaces` | 本机网卡列表 |

```pwsh
.\PxeServer.exe -debug-port 18080
$addr = (Get-Content .\config.json -Raw | ConvertFrom-Json).runtime.debug_addr
Invoke-RestMethod "http://$addr/selftest" -NoProxy   # 有系统代理时需加 -NoProxy
```

安全限制：带 `Origin` 头的请求（跨站）或 `Host` 与监听地址不符的请求（DNS 重绑定）一律返回 `403 forbidden`。

## 界面文案（i18n）

中文（`zh-Hans`）为源语言，缺译文时回落至此；设置页切换后存入 `config.json` 的 `language`（留空跟随系统）。

| 路径 | 作用 |
| --- | --- |
| `internal/locales/zh-Hans.json` | 源语言文案；带参消息用 `"@key": {"placeholders": …}` 声明 |
| `internal/locales/en.json` | 英文译文，key 与参数名必须与源语言一致 |
| `internal/locales/catalog_gen.go` | `go tool mygo generate` 生成物，禁止手改 |
| `internal/locales/locales_test.go` | 校验键集合与占位符一致性 |

新增文案流程：`zh-Hans.json` 加 key → `en.json` 补译文 → `go tool mygo generate` → `go tool mygo i18n check` → 代码调用 `locales.Xxx()`。复数使用 ICU `{count, plural, other {# 条}}`（英文需写 `one`/`other`）。

**翻译边界**：
- 界面控件、弹框、校验错误走 `internal/locales`；协议/字段名不译（`DHCP`、`TFTP`、`ProxyDHCP`、`MAC`、`option252`、`server_ip`）。
- 运行日志（`DHCPd：`/`TFTPd：`/`HTTPd：`）、`cmd/pxed` 输出与 `debugapi.go` JSON 字段保持中文。
- 生成的 `httpboot.ipxe` 与菜单条目保持英文，仅模板注释跟随界面语言。

## 语义化版本与发版

版本号遵循 `X.Y.Z`（不兼容升 `X`、兼容新增升 `Y`、修 Bug 升 `Z`，高位升级低位归零；`0.y.z` 为初始开发），支持 `-alpha`/`-beta`/`-rc` 预发布后缀与 `+` 构建信息。

```pwsh
pwsh ./Scripts/release.ps1 0.5.0        # 校验格式与干净工作区，打本地标签 v0.5.0
pwsh ./Scripts/release.ps1 0.5.0 -Push  # 推送标签触发 GitHub Actions 发布
```

### CI / Release 流程

| workflow | 触发条件 | 动作 |
| --- | --- | --- |
| `ci.yml` (`check`) | push `main`/`master`、PR | `gofmt -l`、`go vet ./internal/...`、`mygo generate` 一致性校验、`go test -race ./internal/...`（Linux） |
| `release.yml` (`meta`) | 仅 `v*` 标签 | 校验语义化版本标签，解出版本号与是否预发布 |
| `release.yml` (`build`) | 同上，`windows-latest` + `ubuntu-latest` 矩阵 | `build.ps1 -Target <平台> -Package -Version …` + 构建 `pxed` + `-selftest` 冒烟 + 打包为 artifact（Linux 那次额外跑 `gofmt`/`vet`/`test`） |
| `release.yml` (`publish`) | 同上 | 汇总两平台资产、生成 `SHA256SUMS.txt`、创建 Release（含 `-` 自动标 Pre-release；重跑时覆盖资产） |

发布资产：

| 资产 | 平台 |
| --- | --- |
| `PxeServer-<tag>-windows-amd64.zip`（`PxeServer.exe` + `pxed.exe` + README / LICENSE） | Windows |
| `pxeserver_<版本>_amd64.deb` / `pxeserver-<版本>-1.x86_64.rpm` / `PKGBUILD` | Linux |
| `pxeserver-<版本>-linux-amd64.tar.gz` | Linux（`install.sh` 装到 `~/.local`） |
| `PxeServer-<tag>-linux-amd64-cli.tar.gz`（命令行 `pxed`） | Linux |
| `SHA256SUMS.txt` | — |

发布说明由 workflow 用 `git log` 自动生成，正文里固定提醒「压缩包不含引导二进制」（见 [boot-files.md](boot-files.md)）。

### 版本号注入

- **GUI (`PxeServer`)**：`Scripts/build.ps1 -Package -Version X.Y.Z`（Linux 用 `Scripts/build.sh -p -v X.Y.Z`）构建前临时改写 `mygo.json` 的 `version`（已自动剔除 `+` 构建信息），构建后还原；`mygo.App.Version()` 读回展示。开发构建为 `0.0.0-dev`。
- **Linux 包**：deb / rpm 的 metadata 与产物文件名同样按 `mygo.json` 的 `version` 生成，所以发版必须先过 `build.ps1 -Package -Version` / `build.sh -p -v`，不要直接 `go tool mygo build`。
- **CLI (`pxed`)**：通过 `-ldflags "-X main.Version=..."` 注入。
