# AGENTS.md

本文件只写**约定**与**路径**。原理、背景、排错、方案对比一律放 `docs/`，不要写进这里。

## 路径

| 路径 | 作用 |
| --- | --- |
| `main.go` | 唯一的主包文件：Viva 启动、窗口装配、提权分支（`-firewall-*`） |
| `vivahead.go` | 仅在 `-tags vivahead` 的调试构建里编入 `headless/auto`：`VIVA_HEADLESS=1` 时提供截图与布局自检，发布构建不含 |
| `viva.toml` | Viva 应用清单：名称 / 标识 / 版本占位（`0.0.0-dev`）/ 可执行文件名 / 图标 / Linux 菜单描述与译文 |
| `deps_test.go` | 依赖方向的机械校验（`go list` + 源码扫描）：不 import 主包、不直接打印、分层不得反向 |
| `cmd/pxed/main.go` | 无界面入口；`cmd/pxed/helpers.go` 为 `-selftest` 自检 |
| `internal/app/app.go` | `App`：生命周期、`Status`、关于信息、版本（`var version` 与 `viva.toml` 一致）；同目录 `services.go` 起停服务、`config.go` 配置持久化、`menu.go` 菜单读写、`logs.go` 日志、`dialogs.go` 文件与目录选择、剪贴板、`picker_{linux,other}.go` 按桌面挑目录选择器（`kdialog` / `zenity`，都没有就用 Viva 的目录选择器）、`firewall.go` 防火墙包装、`debugapi.go` 本地调试接口框架（仅 `-debug-port` 开启，只监听 `127.0.0.1`），端点分在 `debugapi_logs.go` / `debugapi_dhcp.go` / `debugapi_services.go` |
| `internal/ui/` | Viva 原生界面：`ui.go` 是状态、页面函数 `page()` 与顶层装配，`action.go` 一次操作的抽象（结果、异步、脏检查），`widget.go` 跨页面通用控件，`home.go`/`settings.go`/`menu.go`/`arch.go`/`logs.go`/`leases.go`/`about.go` 每页一个文件（主页另分 `iface.go` 网卡联动、`privilege.go` 授权交互；只调 `App` 的导出方法） |
| `internal/config/` | `config.go` 为 `Config`（字段 = 界面控件；`IfaceProfiles` 例外，是按网卡名存的地址记忆，选中/切走网卡时套用与回写）与默认值、`normalize.go` 校验与回落、`persist.go` 读写盘与 `runtime.*`、`net.go` 默认路由网卡的 IP 探测、`path.go` 为 `DefaultPath()`（exe 同目录可写就用它，否则回落用户配置目录）、`doc.go` 为文件地图 |
| `internal/config/extra.go` | 额外 DHCP 选项解析 |
| `internal/netaddr/netaddr.go` | IPv4 位运算（`ToU32` / `FromU32` / `Add`）与区间判断 `InRange`：配置校验、地址池、界面推算共用这一份 |
| `internal/human/human.go` | 体积格式化 `Bytes`（日志与索引页共用） |
| `internal/logbook/logbook.go` | 日志级别（`I`/`W`/`E`）与内核包的 `Logger` 回调签名 |
| `internal/pxe/services.go` | 服务编排：`Start` / `Stop` 与启动错误定位；`menu.go` 是 iPXE 菜单读写与 `MenuURL` |
| `internal/locales/zh-Hans.json` / `en.json` | 界面文案（源语言 / 英文）；`catalog.go` 是加载与格式化，`catalog_gen.go` 为 `go run ./tools/localegen` 生成物；见 `docs/dev-release.md` 的「界面文案（i18n）」 |
| `tools/localegen/` | 文案访问器生成器：读 `zh-Hans.json` 写 `internal/locales/catalog_gen.go` |
| `tools/desktopfile/` | 按 `viva.toml` 写本机安装的 `.desktop` 菜单项（`install-local.sh` 调用） |
| `internal/dhcp/packet.go` | 手写 BOOTP/DHCP 编解码（236 头 + cookie + TLV） |
| `internal/dhcp/` | DHCP / ProxyDHCP：`server.go` 生命周期与读循环、`dispatch.go` 报文分发与消息语义、`reply.go` 应答构造（option 43/66/67）、`transport.go` UDP 收发、`pool.go` 地址池与租约、`log.go` 日志级别与合并、`doc.go` 为文件地图 |
| `internal/dhcp/broadcast_{windows,unix}.go` | `SO_BROADCAST` |
| `internal/dhcp/network_linux.go` / `network_generic.go` | 套接字绑在哪：Linux 按**网卡**（`0.0.0.0` + `IP_PKTINFO` 收、按 `ipi_ifindex` 发，网卡没地址也照常监听），其余平台按 `server_ip` 绑。差异只在这两个文件，改「能不能启动」先看这里 |
| `internal/firewall/firewall_windows.go` | 防火墙策略：放行 / 撤销 / 状态 / 提示（`rule_` 规则、`elevate_` 提权、`marker_` 标记） |
| `internal/firewall/firewall_other.go` | 非 Windows 的占位实现（`Supported()` 恒为假，界面因此隐藏防火墙那一段） |
| `internal/single/single_{windows,linux,other}.go` | 单实例保护：Windows 命名互斥体 `Local\PXE Server` + 拉前台；Linux `flock` 锁文件 `runtime_dir/pxe-server.lock`，只提示不激活窗口 |
| `internal/netif/netif.go` | 网卡枚举（界面「网卡」下拉数据源） |
| `internal/priv/priv_{linux,other}.go` | 特权端口检测：Linux 读 `/proc/self/status` 的 `CapEff` 判 `CAP_NET_BIND_SERVICE`，其余平台恒真；界面据此提前提示并拦住「启动」 |
| `internal/shell/shell_{windows,other}.go` | 用系统默认程序打开文件 |
| `internal/tftp/server.go` | 只读 TFTP，blksize 1468 + tsize |
| `internal/httpd/` | HTTP 静态服务：`server.go` 生命周期与路由（wimboot / iPXE kernel）、`iso.go` 为 `/iso/` 路由、`index.go` 为目录索引页 |
| `internal/isorom/iso.go` | ISO9660 只读视图（ISO 直连已剥离，仅余后端；见 `docs/scope.md`） |
| `boot/menu.ipxe` | 示例 iPXE 菜单（**唯一入库**的 boot 文件） |
| `Scripts/patch-packages.sh` | 打包期授权：viva package 出包之后给 PKGBUILD 追加 `install=pxeserver.install` 与 `post_install`/`post_upgrade`，有工具时再给 deb 注入 `postinst`、给 rpm 重建 `%post`（缺 `dpkg-deb` / `rpmbuild` 就跳过）；由 `build.sh` / `build.ps1` 在出包后调用 |
| `Scripts/install-local.sh` | 装到本机（仅 Linux 桌面）：把 `pxeserver`（与可选的 `pxed`）与图标拷到 `~/.local/opt/pxeserver/`，用 `tools/desktopfile` 写菜单项到 `~/.local/share/applications/<id>.desktop`（`config.json` / `PXE-server.log` / `boot/menu.ipxe` 不在覆盖范围），装完 `pkexec setcap cap_net_bind_service=+ep`（失败只提示）；由 `build.sh -i` / `build.ps1 -Install` 调用 |
| `Scripts/build.ps1` / `Scripts/build.sh` / `Scripts/release.ps1` | 本地构建：默认只出可执行文件，`-p` / `-Package` 才用 `viva package` 出 tar.gz / deb / rpm / PKGBUILD（发版与 CI 必须带）。`build.ps1` 管 Windows 与交叉（`-Test`、`-Package`、`-Install`、`-Version X.Y.Z`、`-Target windows|linux`、`-Arch`），`build.sh` 是不需要 PowerShell 的 Linux 等价物（`-p`、`-i`、`-t`、`-v`、`-a`）；两者产物约定一致，都落在 `build/`。`release.ps1` 打标签发版（`Scripts/release.ps1 X.Y.Z [-Push]`）；脚本一律放 `Scripts/` |
| `viva.toml` | 见上：打包配置与 `[app] version`（唯一来源；与 `internal/app/app.go` 的 `var version` 一致，`-Version` / `-v` 构建期临时改写两处再还原） |
| `.github/workflows/ci.yml` / `release.yml` | `ci.yml` 跑分支 / PR 的格式、vet、Viva 页面检查、文案生成物与测试；`release.yml` 仅语义化版本标签（`vX.Y.Z`，可带 `-alpha/-beta/-rc`）触发，Windows + Linux 双平台矩阵构建后统一发布 |
| `config.json` | 本地运行态，已 gitignore，不入库 |
| `docs/` | 全部说明文档，索引见根 `README.md` |

## 约定

### 代码质量
- 始终以干净、模块化的方式写代码：架构合理、职责分离，新逻辑放到语义最近的位置，而不是随手塞进现有文件。
- 不为满足单次需求硬塞功能；找不到自然的落点、或认为需要先重构才干净时，**先停下说明理由**，确认后再动手。

### 语言与文本
- 仓库全部文档、注释、日志、提交信息用**简体中文**；iPXE 菜单、协议字段名保持英文。
- 界面文字（按钮、标签、弹框、校验错误）一律走 `internal/locales`：改文案先改 JSON 再跑 `go run ./tools/localegen`；新增带参消息要在源语言里声明 `@key.placeholders`，并同步 `en.json`。日志保持中文不译（`docs/dev-release.md` 的「界面文案（i18n）」）。
- 换行全仓 LF（`.gitattributes` 已声明 `* text=auto eol=lf`）；二进制扩展名标 `binary`。
- 提交信息用 `type(scope): 摘要`，如 `feat(ui): …`、`docs: …`、`ci: …`、`fix(release): …`。

### Go 代码
- 模块名 `pxeserv`，Go 1.27.3；依赖只有 `vivaui/viva`（`replace` 到 `KiLiMe/viva` fork）、`kdomanski/iso9660`、`pin/tftp/v3`、`golang.org/x/sys`。**不要随意加依赖**。
- 内核与 UI 解耦：`internal/*` 不 import 主包，也不直接打印；日志一律走 `internal/logbook.Logger` 回调。级别由写日志的一端标注：`a.Logf`（信息）、`a.Warnf`（警告，客户端侧失败、端口没绑上这类）、`a.Errorf`（本次运行真的坏了）。`deps_test.go` 机械校验“不 import 主包、不直接打印”以及分层反向依赖（界面看不到服务内核、`App` 不 import 界面）。
- 布局固定：根目录只放 `main.go`（+`vivahead.go`、`deps_test.go`）。界面代码放 `internal/ui`（只调 `App` 的导出方法，不 import 内核包）；服务编排、配置持久化、日志、菜单、选文件对话框、调试接口放 `internal/app`（按职责分文件，别堆回一个文件）；能被独立测试的纯逻辑放各自的 `internal/<名字>` 包；小工具放 `tools/<名字>`。新功能不要往根目录加文件。
- 平台差异按文件后缀分：`*_windows.go`、`*_linux.go`，其余平台落实在 `*_other.go`（构建约束 `!windows && !linux`），对外只暴露同一个函数名，调用处不写 `runtime.GOOS` 分支。
- 日志前缀统一 `DHCPd：` / `TFTPd：` / `HTTPd：`（**全角冒号**），其后接句子；术语用中文（`架构`、`地址池`），MAC 保持 `MAC=`。
- `Config` 结构体字段与界面控件大多一一对应；新增字段同步 `internal/config/config.go` 与界面，并考虑 `normalize` / 运行态（`runtime.*`）回落逻辑。二者都是例外：`Runtime`、`IfaceProfiles` 由程序自己维护，不绑控件。
- 面向用户的错误信息写中文（`errors.New("…")` 亦同）。
- 测试：表驱动、`TestXxx` 命名、断言用标准库 `testing`，**不引测试框架**；DHCP 相关用构造报文字节流的方式验证，不依赖真实网络/管理员权限；界面测试用 `viva/app` 的无窗口 `Driver`（见 `internal/ui/ui_test.go` 的 `render`）。新增逻辑要带测试。
- 提交前必须过 `go vet ./...`、`go tool viva vet ./...` 与 `go test ./...`（`./Scripts/build.sh -t` 一并做）。
- 版本号：遵循语义化版本 `X.Y.Z`，细节与发版流程见 `docs/dev-release.md`。`viva.toml` 的 `version` 与 `internal/app/app.go` 的 `var version` 必须一致（`build.ps1 -Version` / `build.sh -p -v` 构建时临时改写两处，界面与「关于」读后者）；命令行用 `-X main.Version=`。不要硬编码版本。
- Viva 的页面函数只声明，不改状态；需要改状态时在控件的 `.Clicked()` / `.Changed()` 里做，删列表项用 `ui.After`。后台结果回界面一律经 `UI.post`（`app.Delivery`）再 `Invalidate`，不要在协程里直接写界面字段。

### 资源与产物
- 不往仓库放二进制（`*.efi`、`*.kpxe`、`*.wim`、`*.iso` 等已被 `.gitignore` 排除）；仓库里没有引导文件，需要时按 `docs/boot-files.md` 自取。
- 临时文件/脚本放 `tmp_<用途>/`（已 gitignore），用完删除。
- 不提交 `config.json`、`debug-port.txt`、`firewall-ok.txt`、`build/`。
- 不留 `rsrc_windows_*.syso`：图标 / 版本 / manifest 都由 `go tool viva build` 写入，残留的旧 syso 会静默盖掉它们（两个构建脚本都会先删）。

### 文档
- 细节写进 `docs/`：新增或修改行为时同步对应篇章，并在根 `README.md` 的文档表补/改一行。
- 文档间用相对链接互引；排错先指向 `docs/troubleshooting.md`，能力边界指向 `docs/scope.md`。
- 常用命令、环境准备等操作说明写在 `docs/getting-started.md`，本文件不再维护命令清单。
