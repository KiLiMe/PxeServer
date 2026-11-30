# 排错手册

## 1. 客户端反复 `DHCPDISCOVER`、始终 `0.0.0.0`

- **现象**：日志不断输出 `DHCPd：MAC=… DHCPDISCOVER → OFFER …`，但始终没有 `REQUEST`/`ACK` 和 `TFTPd：` 请求。
- **原因**：开启了 `ProxyDHCP`，但当前网段没有其他 DHCP 服务器；代理模式只下发 PXE 启动信息，不分配 IP。
- **解法**：取消勾选 `ProxyDHCP`（切换为普通 DHCP），保存后重启服务。

## 2. UEFI 文件下完后卡死在厂商 Logo / 转圈

- **现象**：iPXE 菜单正常，`.wim` 等文件全部下载完成后屏幕卡死，服务端不再收到 WinPE 的后续 DHCP 请求。
- **原因**：使用了全驱动版 `ipxe.efi`。它在启动时调用 `DisconnectController()` 接管网卡，退出时调用 `ExitBootServices()` 后部分固件无法恢复网卡状态导致挂死。
- **解法**：改用 **`snponly.efi`**（只通过固件 `EFI_SIMPLE_NETWORK_PROTOCOL` 收发包，退出时网卡状态不变）。
- **辨别手里的文件**：按 Latin-1 搜索字符串，全驱动版含 `i219`/`net80211`（约 1.1 MB），`snponly` 版含 `SNPONLY`（约 200~300 KB）。

## 3. Legacy BIOS 报 `PXE-E74` 后退出

- **现象**：老式 PXE ROM 屏幕报 `PXE-E74: Bad or missing PXE menu and/or prompt information` 后 `PXE-M0F` 退出，或不取文件直接去问 `udp:4011`。
- **原因**：BIOS/Legacy 固件看到 Option 43 或 Option 60/66/67 时会进入严格「PXE 发现」流程，对菜单子选项格式极度挑剔。
- **内置机制**：服务端对 `arch < 6` 的 BIOS 客户端已强制走最小应答——**不发 Option 43/60/66/67**，仅写 BOOTP 固定字段 `file` 与 `siaddr`（回归测试见 `internal/dhcp/option43_test.go` 的 `TestLegacyGetsMinimalReply`）。若仍异常，检查是否通过「额外 DHCP 选项」手工注入了冲突选项。

## 4. 移动了程序目录后，防火墙状态变成「未放行」

- **现象**：把 `PxeServer.exe` 换到别的目录后，设置页状态变成「未放行」，下面提示「程序已移动（原路径 …），请重新放行」；客户端拿不到 IP 或文件。
- **原因**：放行规则绑的是程序的绝对路径（`-Program <exe 路径>`），旧规则仍指向旧位置；`config.json` 也在 exe 同目录，换目录后是全新配置，放行标记为空。
- **解法**：在新位置点一次「设置 → 放行程序」，同名旧规则会先删后建，不会重复；然后按新目录重设启动目录与地址池。

## 5. 双击第二次没反应

- **现象**：已经开着一个界面时再启动一个，新进程一闪而过（Linux 终端里只印一句「已有一个 PXE 启动服务器在运行。」）。
- **原因**：单实例保护生效：第二个进程抢不到单实例锁（Windows 命名互斥体 `Local\PXE Server`，Linux `runtime_dir/pxe-server.lock` 上的 `flock`），退出。
- **解法**：无需处理；Windows 会把已有窗口拉前台（Linux 不做窗口激活，自己切过去）。要同时跑两个服务端，请用 `pxed` 并改端口/启动目录（两份会争 67/69/80，默认配置下第二份必然失败）。

## 6. Linux 上服务起不来：`bind: permission denied`

- **现象**：日志里 `DHCPd：` / `TFTPd：` 报绑定 `:67` / `:69` 失败，服务按钮弹回未运行；`pxed` 直接退出。
- **原因**：低于 1024 的端口是特权端口，普通用户绑不了（Windows 没这个限制，所以界面里不会提示）。
- **提前提示**：Linux 上程序启动时会读 `/proc/self/status` 的 `CapEff`（第 10 位 = `CAP_NET_BIND_SERVICE`），判断不了就退回按 `euid==0` 粗判（`internal/priv`）。没有该能力时：
  - 主页顶部直接画出这条提示（一句话结论 + 「一键授权」「复制命令」两个按钮，命令里的路径是本进程的可执行文件）；
  - 点「启动」会被立刻拦下并弹提示，不会真去绑端口，配置仍照常保存；
  - `pxed` 在 `pxe.Start` 之前就往 stderr 打一行同样的提示（仍继续启动，后续错误处理不变）。
  - `setcap` 对已在运行的进程不生效，改完必须重启程序；`CapEff` 显示的是 effective 位，systemd 用 `AmbientCapabilities` 才能让这一位保留下来。
- **解法**：任选一种——
  - 点主页黄条右侧的「一键授权」：界面走 `pkexec`（polkit，桌面弹认证框）执行 `setcap`，能力打在当前可执行文件上。密码输完即可，但当前进程的 `CapEff` 不会变——要下一次 `exec` 才生效，所以黄条换成绿条并在右侧给出「立即重启」（先存配置，再 `syscall.Exec` 自己，同一 PID）。授权后会用 `getcap` 复核文件：容器 / overlayfs / 网络文件系统上 `setcap` 可能“成功”却没写进 xattr，这时会直接报「文件上没有该能力」，而不是让你重启完再撞一次 `bind: permission denied`。文件已经带能力时按钮不再弹认证框，点了直接成功。无桌面（SSH / 无 polkit agent）时 `pkexec` 不可用，弹框会直接说清楚，回退到下一种手工方式。
  - `sudo setcap 'cap_net_bind_service=+ep' /opt/pxeserver/pxeserver`（或你解压/编译出来的路径），之后普通用户可直接运行。用 `.deb` / `.rpm` / PKGBUILD 装的包在**安装与升级**时都已由包脚本自动授权（deb 的 `postinst`、rpm 的 `%post`、PKGBUILD 的 `post_install`/`post_upgrade`，由 `Scripts/patch-packages.sh` 注入），不用再手动跑 `setcap`。
  - `sudo ./pxeserver` / `sudo ./pxed`（注意 `config.json` 与 `PXE-server.log` 会落在当前目录，且归 root 所有）。
  - 用 systemd 服务并加 `AmbientCapabilities=CAP_NET_BIND_SERVICE`。
- **附带**：Linux 的防火墙按端口而不是按程序，界面不提供「放行程序」；开着 firewalld 的发行版（Fedora / RHEL / openSUSE）要自己开：`sudo firewall-cmd --add-service=dhcp --add-port=69/udp --add-port=80/tcp`（HTTP 端口按你配的改）。ufw 同理：`sudo ufw allow 67/udp` 等。

## 7. 启动时报 `无法绑定 <IP>:67`（服务器 IP 不是本机网卡地址）

- **现象**：Windows 上点「启动」后弹「DHCP 服务启动失败」，正文含 `无法绑定 192.168.5.1:67（请确认「服务器 IP」是本机某块网卡上的地址）：listen udp4 … bind: …`。
- **原因**：`config.json` 里的 `server_ip` 已不属于本机任何一块网卡——网卡 IP 被路由器重分、网卡被禁用/拔出、配置文件从别的机器拷来，或手工改过。服务端**不会**退回监听 `0.0.0.0:67`：那样虽然能绑上，但应答里的 Option 54 / Option 66 仍是这个地址，客户端会一直卡在 `Configuring`，比直接报错更难查。
- **解法**：回主页在「网卡」下拉里重新选择本机网卡（会同步 `server_ip` 与广播地址），保存后重启服务；或直接编辑 `config.json` 的 `server_ip`。

## 8. Linux 点「选择目录」没反应，程序随后退出

- **现象**：KDE 等桌面点「选择目录」后目录选择器始终不出现，过一会儿窗口消失；`journalctl --user` 里能看到
  `Gtk:ERROR:../gtk/gtk/gtkfilechoosernativeportal.c:532:gtk_file_chooser_native_portal_hide: assertion failed: (data != NULL)` 与 `Bail out!`。
- **原因**：可执行文件带 `cap_net_bind_service`（「一键授权」或 `setcap` 打上去的），而 `GTK_USE_PORTAL=1` 会让选择器改走桌面门户。`xdg-desktop-portal` 拒绝为带能力的进程服务——日志里是 `Portal operation not allowed: Unable to open /proc/<pid>/root`——门户选择器根本建不出来，GTK 在收尾时又断言失败，进程直接 `SIGABRT`。
- **解法**：不要设 `GTK_USE_PORTAL=1`（程序自己也不再设置它）。`XDG_CURRENT_DESKTOP` 认得出的桌面会用原生选择器：KDE / LXQt / DDE 用 `kdialog`，GNOME / XFCE / Cinnamon 等 GTK 桌面用 `zenity`；两者都没装（或桌面不认识）时用 GTK 内建对话框，功能一样、只是外观不跟随桌面。如果环境里已经设了 `GTK_USE_PORTAL`，`env -u GTK_USE_PORTAL ./pxeserver` 启动即可。带 `cap_net_bind_service` 的文件不要指望门户类对话框。

## 9. 手选的网卡重启后又变回「手动填写」，服务器 IP / 地址池也被改了

- **现象**：`config.json` 里的 `iface`、`server_ip`、`pool_start` 被改回默认值；日志里能看到
  `W 配置：…：地址池起始 192.168.5.2 与本机 192.168.1.151/255.255.255.0 不在同一子网`（旧版本还会紧跟一句「已改用默认配置」并直接覆盖磁盘）。
- **原因**：换了网卡（或新网卡还没插线、静态地址没生效）时，旧地址池仍指向上一个网段。旧版本把这种「能自动纠正」的情况当成整份配置非法：回落默认值并**写盘**，于是用户手填的服务器 IP、网卡记忆一起丢了。
- **现在的行为**：读配置失败只在内存里回落默认值，磁盘上的 `config.json` 原样保留，主页顶部红条提示「配置读取失败：…（磁盘上的 config.json 未改动）」；地址池/广播/Next server 不在服务器子网时自动拉回（地址池从 `.2` 起、撞上服务器或网关就往后挪，Next server 落回 `server_ip`、广播落回本网段广播），并在日志里留一条 `配置：…已改为 …`。Next server 单拿出来说一句：它比别的字段更要命——客户端拿着本网段的 IP，却被 DHCP 指向另一个网段取启动文件，而 PXE 阶段它还没有路由，表现就是「拿到地址后卡住、服务端一条 TFTP 日志都没有」。
- **解法**：在「网卡」下拉里重新选一次网卡并保存；或直接改 `config.json`。网卡暂时没地址是正常的——插上网线、静态地址生效后无需重启，服务会自己开始应答（见第 11 节）。

## 10. 换网卡要重填一遍 IP 和地址池

- **现象**：在 `enp3s0` 上用 `192.168.5.x` 调试，切到 `enp2s0` 的 `192.168.1.x` 后，再插回 `enp3s0` 得重新敲一遍 IP、掩码、地址池。
- **现在的行为**：程序按网卡名记下上一套「服务器 IP / 子网掩码 / 广播地址 / 地址池起始 / 地址池大小」（`config.json` 的 `iface_profiles`），切回那块网卡时整套套用，提示「已套用上次在网卡 enp3s0 上的设置」，网卡暂时没地址也照套。启动文件、根目录、语言这类整机设置不参与记忆。
- **什么时候回写**：切走网卡、点「保存配置」时把当前这套写回该网卡名下。只在界面上手改、不保存就关窗口，改动不会进记忆表。切网卡时 `next_server` / 网关 / DNS 若还指着上一块网卡的服务器 IP，会跟着新 `server_ip` 一起走；你单独指定过的不动。
- **开机后网卡地址比程序晚到**：启动时若 `iface` 记住了、且该网卡已有 IPv4，用新配置套用记忆；没记过则用网卡当前实地址刷新 `server_ip`（日志 `服务器 IP 已跟随网卡 enp3s0 的当前地址从 … 改为 …`），随后地址池跟随纠偏。
- **注意**：记忆表里存的地址是**上次在界面上确认的值**，不受系统侧改动静态 IP 影响。系统里把 `enp3s0` 从 `192.168.5.1` 改成 `192.168.5.50` 后，要在界面上重选（或手改）一次并保存，否则仍会套回 `.1` 并因「网卡上没有这个地址」而启动失败。

## 11. 网线还没插/客户端还没上电，想先把服务起起来

- **现象**：不给 `enp3s0` 插线（或客户机还没开机）时点「启动」，旧版本弹「网卡 enp3s0 当前没有链路（网线未插），因此还没有地址 192.168.5.1；插好线后再启动」，服务起不来。
- **现在的行为**（Linux）：服务**按网卡**绑定，网卡上没有 `server_ip` 也照常启动，日志给一条 `DHCPd：网卡 enp3s0 上还没有地址 192.168.5.1，先按网卡监听；插上网线后自动应答`。线插上、静态地址在系统里激活的那一刻就开始应答，**不用重启服务**。
- **前提**：配置里的「网卡」要有值；网卡名不存在（拔掉了、被改了名）仍然启动失败。Windows 不变，仍要求 `server_ip` 是本机某块网卡上的地址（原因见 `docs/architecture.md`「单网段限制与广播 socket 绑定」）。
- **注意**：没地址时广播应答只能走 `255.255.255.255`（算不出子网广播）。绝大多数 UEFI/BIOS 客户端都收，但个别只认子网广播的固件要等网卡拿到地址后才认得——那时已经自动切回 `192.168.5.255`。
- **网卡始终拿不到地址**：`192.168.5.1` 得由系统侧配给这块网口（NetworkManager 的手动连接、`ip addr add` 都行），程序不替你改系统网络。用 `nmcli connection show <连接名> | grep interface-name` 确认 Connection 真的绑到了这块网卡——绑定为空时它永远不会激活，表现就是"线插了、还是没地址"。
