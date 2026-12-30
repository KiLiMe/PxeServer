# 开发、构建与发版

## 本地构建

Windows（或任意平台交叉构建，需要 PowerShell 7）：

默认只出「能直接跑」的那一份：Windows 是 `build/PxeServer.exe`，Linux 是 `build/linux-<arch>/pxeserver`。要发版产物才加 `-p` / `-Package`。

```pwsh
pwsh ./Scripts/build.ps1 -Test                          # go vet + go test，再出 build/PxeServer.exe
pwsh ./Scripts/build.ps1                                # 同上，不跑测试
pwsh ./Scripts/build.ps1 -Target linux                   # 交叉出 Linux 单文件 build/linux-<arch>/pxeserver
pwsh ./Scripts/build.ps1 -Target linux -Package -Version 0.2.0   # 发行物：可执行文件 + tar.gz / deb / rpm / PKGBUILD
pwsh ./Scripts/build.ps1 -Target linux -Install           # 装到本机：~/.local/opt/pxeserver + 菜单项
```

Linux（**不需要 PowerShell**，`Scripts/build.sh` 是 `build.ps1 -Target linux` 的等价物，`-p` 对应 `-Package`）：

```bash
./Scripts/build.sh -t                 # go vet + go test，再出 build/linux-<arch>/pxeserver
./Scripts/build.sh                    # 同上，不跑测试
./Scripts/build.sh -p                 # 发行物：可执行文件 + tar.gz / deb / rpm / PKGBUILD
./Scripts/build.sh -p -v 0.2.0-rc.1   # 临时改 viva.toml 与 internal/app/app.go 的版本号，构建后还原
./Scripts/build.sh -p -a arm64        # 换目标架构（默认 go env GOARCH）
PXESERVER_LINUX_BACKEND=gtk ./Scripts/build.sh   # 用 GTK3 外壳（默认是 XCB 外壳，Wayland 经 XWayland）
```

命令行版：`go build -o build/pxed ./cmd/pxed`（Windows 加 `.exe`）。

### 装到本机（`-i` / `--install` / `-Install`）

默认构建只管出可执行文件，`-i` 顺便把它装成用户级应用，与 wt-go 的 `--install` 同一套思路（实现在 `Scripts/install-local.sh`，两个构建脚本都调它）：

- 目的地 `~/.local/opt/pxeserver/`：`pxeserver` 与 `pxeserver.png`（图标）先写 `.new` 再改名，正在跑也不会 `ETXTBSY`；菜单项 `~/.local/share/applications/com.kilime.pxeserver.desktop` 由 `tools/desktopfile` 按 `viva.toml` 生成（名称、描述与译文都来自清单），`Exec` / `Icon` 是绝对路径，`Path=` 钉住工作目录（`config.json` 的 `tftp_root` 默认是相对路径 `./boot`），随后 `update-desktop-database` / `kbuildsycoca` 刷缓存。
- `~/.local/opt/pxeserver/config.json` 与 `PXE-server.log` 本来就在 exe 同目录：升级只换二进制与图标，这两样与 `boot/menu.ipxe` 原样保留。
- 装完给二进制加 `CAP_NET_BIND_SERVICE`（`pkexec setcap`，仅在桌面会话里弹框；没有桌面、没有 `libcap` 或认证被取消都只打印一行 `sudo setcap ...`，不让安装失败——界面顶部的「一键授权」照样能补）。拷贝换了 inode，能力每次都会丢，所以每次装都重做。
- 命令行版 `pxed` 不在构建产物里：自己 `go build -o build/linux-<arch>/pxed ./cmd/pxed` 放进去，`-i` 会一并安装（与界面版共用同一份 `config.json`，只是不能同时运行）。
- `-i` 与 `-p` / `-Package` 互斥：一个装到用户目录，一个出包交给包管理器（能力由包里的 `postinst` / `%post` 授权）。`-i` 只认 Linux 目标。

### 构建与打包说明

- 默认（不带 `-p` / `-Package`）是开发构建：只出可执行文件，包装只有发版才用得上。`-v` / `-Version` 只在发行构建里生效，单独给会被忽略并提示。发版与 CI 必须带 `-p`（`build.ps1` 是 `-Package`）。
- `build.ps1` 的 `-Target windows|linux`（默认 `windows`）与 `-Arch`（默认跟随 `go env GOARCH`）选择产物，两个平台都能从任意平台交叉构建；Windows 目标本来就只有 exe 一个文件，`-Package` 对它无影响。`build.sh` 只管 Linux：参数写错、版本号不是 `X.Y.Z` 开头都在干活前就报错退出，版本号改写由 `trap` 在退出时还原，构建失败也不留脏改动。
- 两个脚本的产物约定一致：全部落在 `build/`，Linux 在 `build/linux-<arch>/`，`release.yml` 直接取用。改一边的行为要同步另一边。
- Linux 发行构建（`-p`）先出可执行文件 `build/linux-<arch>/pxeserver`，再把它交给 `go tool viva package --program` 一次产出：`pxeserver_<版本>_<deb架构>.deb`、`pxeserver-<版本>-1.<rpm架构>.rpm`、`pxeserver-<版本>-linux-<arch>.tar.gz`（内含 `install.sh`，解压后可装到 `~/.local`）、`PKGBUILD`、`.SRCINFO`。版本号里的 `-rc.1` 在 deb / rpm 里写成 `~rc.1`（包管理器认的排序写法，由 viva 处理），tar.gz 保持原样。
- **打包期授权**：两个脚本在 viva 出包之后调 `Scripts/patch-packages.sh <产物目录>`，把「装完就 `setcap cap_net_bind_service=+ep <程序>`」写进包：PKGBUILD 追加 `install=pxeserver.install`（`makepkg` 只认这个入口才会把脚本随包带上）与 `post_install`/`post_upgrade`，deb 注入 `DEBIAN/postinst`，rpm 按原包元数据重建 spec 后追加 `%post`。程序路径按 viva 的布局取：deb / rpm 是 `/usr/bin/pxeserver`，PKGBUILD 从清单里读 `pkgname` / `_exe`（`/opt/pxeserver-bin/pxeserver`）。工具缺失（无 `dpkg-deb` / `rpmbuild`）就跳过并提示，注入失败会还原原包而不是让发布卡住；`release.yml` 的 Linux job 装 `rpm` 后全量注入，所以 `PKGBUILD` 之外那两种在 CI 完成。脚本里的 `|| true` 是有意的：文件系统不支持 xattr 时不能让安装失败，界面「一键授权」还能兜底。
- 图标（`build/appicon.png`）、exe 版本资源、Windows manifest 均由 `go tool viva build` 写入；两个脚本都会先清理残留的 `rsrc_windows_*.syso`（viva 自己生成资源，旧 syso 会静默盖掉它们）。
- 后端与依赖：界面库是 `github.com/vivaui/viva`，`go.mod` 用 `replace` 指向 `github.com/KiLiMe/viva` 的 fork 伪版本；`tool` 行同样是 `github.com/vivaui/viva/cmd/viva`，所以 `go tool viva` 与库是同一份代码。升级时改 `go.mod` 的 `require` / `replace` 两行再 `go mod tidy`。
- 安装位置与配置路径：`.deb` / `.rpm` 装进 `/usr/bin/pxeserver`，PKGBUILD 装在 `/opt/pxeserver-bin/pxeserver`（`/usr/bin/pxeserver` 是指向它的符号链接），免安装包解压后装到 `~/.local`。`config.json` 优先落在可执行文件同目录；该目录不可写（`/usr/bin`、`/opt`）时回落到用户配置目录 `~/.config/pxeserver/config.json`（`config.DefaultPath()`），`PXE-server.log` 跟着配置文件走。
- 界面截图与布局自检（Viva 的 headless 行协议，只在调试构建里）：

```bash
go build -tags vivahead -o /tmp/pxeserver .
printf 'waitfor "主页" 3000\nlayout\ntree\ntexts\nshot /tmp/pxeserver.png\nquit\n' |
  VIVA_HEADLESS=1 HOME=$(mktemp -d) XDG_RUNTIME_DIR=$(mktemp -d) /tmp/pxeserver
```

  `vivahead.go` 只在 `-tags vivahead` 时编进来（发布构建不含）。常用命令：`layout`（文字溢出 / 被切 / 重叠的检查）、`texts`（这一帧画了什么文本）、`tree`（控件与状态）、`click "启动"`、`expect text "已保存" within 1000`、`shot PATH`；另有 `settle` / `wait MS` 让后台任务落地、动画推进。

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
| `internal/locales/catalog.go` | 内嵌 JSON、按语言格式化（`{name}` 与复数）、`Locale()` / `SetLocale()` |
| `internal/locales/catalog_gen.go` | `go run ./tools/localegen` 生成物，禁止手改 |
| `tools/localegen/` | 生成器（只依赖标准库） |
| `internal/locales/locales_test.go` | 校验键集合与占位符一致性 |

新增文案流程：`zh-Hans.json` 加 key → `en.json` 补译文 → `go run ./tools/localegen` → 代码调用 `locales.Xxx()`。复数用 ICU 子集 `{count, plural, =0 {…} one {# …} other {# …}}`（中文只需 `other`，英文写 `one`/`other`）；运行时格式化支持 `=N` / `one` / `other` 与 `#`。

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
| `ci.yml` (`check`) | push `main`/`master`、PR | `gofmt -l`、`go vet ./...`、`go tool viva vet ./...`、构建脚本语法、`go run ./tools/localegen` 一致性校验、`go test -race ./internal/...`（Linux） |
| `release.yml` (`meta`) | 仅 `v*` 标签 | 校验语义化版本标签，解出版本号与是否预发布 |
| `release.yml` (`build`) | 同上，`windows-latest` + `ubuntu-latest` 矩阵 | `build.ps1 -Target <平台> -Package -Version …` + 构建 `pxed` + `-selftest` 冒烟 + 打包为 artifact（Linux 那次额外跑 `gofmt`/`vet`/`test`） |
| `release.yml` (`publish`) | 同上 | 汇总两平台资产、生成 `SHA256SUMS.txt`、创建 Release（含 `-` 自动标 Pre-release；重跑时覆盖资产） |

发布资产：

| 资产 | 平台 |
| --- | --- |
| `PxeServer-<tag>-windows-amd64.zip`（`PxeServer.exe` + `pxed.exe` + README / LICENSE） | Windows |
| `pxeserver_<版本>_amd64.deb` / `pxeserver-<版本>-1.x86_64.rpm` / `PKGBUILD` / `.SRCINFO` / `pxeserver.install` | Linux |
| `pxeserver-<版本>-linux-amd64.tar.gz` | Linux（内含 `install.sh`，可装到 `~/.local`） |
| `PxeServer-<tag>-linux-amd64-cli.tar.gz`（命令行 `pxed`） | Linux |
| `SHA256SUMS.txt` | — |

发布说明由 workflow 用 `git log` 自动生成，正文里固定提醒「压缩包不含引导二进制」（见 [boot-files.md](boot-files.md)）。

### 版本号注入

- **GUI (`PxeServer`)**：`Scripts/build.ps1 -Package -Version X.Y.Z`（Linux 用 `Scripts/build.sh -p -v X.Y.Z`）构建前临时改写 `viva.toml` 的 `version` 与 `internal/app/app.go` 的 `var version`（已自动剔除 `+` 构建信息），构建后还原；界面「关于」与日志读 `app.Version()`。开发构建为 `0.0.0-dev`。
- **Linux 包**：deb / rpm / tar.gz / PKGBUILD 的 metadata 与产物文件名同样按 `viva.toml` 的 `version` 生成，所以发版必须先过 `build.ps1 -Package -Version` / `build.sh -p -v`，不要直接 `go tool viva build`。
- **CLI (`pxed`)**：通过 `-ldflags "-X main.Version=..."` 注入。
