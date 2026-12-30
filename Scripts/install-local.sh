#!/usr/bin/env bash
# 把本机构建装成用户级应用（Linux 桌面）：一个目录 + 一个菜单项，与 wt-go 的 --install 同构。
# 和 wt-go 有两处不同：
#   - PxeServer 要绑 67 / 69 / 80，装完给二进制加 CAP_NET_BIND_SERVICE：拷贝换了 inode，
#     能力每次都会丢，所以每次都重做（已有就跳过）。失败不致命，界面「一键授权」还能兜底。
#   - 没有 data/ 目录：设置与日志就是 config.json / PXE-server.log，本来就落在 exe 同目录。
#     升级只换二进制与图标，这两个（以及 boot/menu.ipxe）因此原样保留。
# 用法：Scripts/install-local.sh [产物目录]（默认 build/linux-<arch>）
set -euo pipefail

app=pxeserver
cap='cap_net_bind_service=+ep'
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)

die() {
    printf '错误：%s\n' "$1" >&2
    exit 1
}

# 产物目录默认与本机构建一致：build/linux-<架构>。
src=${1-}
if [[ -z $src ]]; then
    arch=$(go env GOARCH 2>/dev/null) || die '没找到 go，推断不出架构：请显式给出产物目录'
    src=$here/build/linux-$arch
fi
src=$(cd -- "$src" 2>/dev/null && pwd) || die "产物目录不存在：$src"
[[ -x $src/$app ]] || die "$src 里没有可执行文件 $app（先跑 ./Scripts/build.sh）"

app_dir=$HOME/.local/opt/$app
menu_dir=${XDG_DATA_HOME:-$HOME/.local/share}/applications
mkdir -p -- "$app_dir" "$menu_dir"

# 先写 .new 再改名：正在跑的实例占着旧 inode，原地写会 ETXTBSY，换名字永远可以。
install_file() {
    cp -f -- "$1" "$2.new"
    mv -f -- "$2.new" "$2"
}

install_file "$src/$app" "$app_dir/$app"
icon_src="$here/build/appicon.png"
[[ -f $icon_src ]] || die "找不到图标：$icon_src"
install_file "$icon_src" "$app_dir/$app.png"
installed=("$app_dir/$app" "$app_dir/$app.png")

# 命令行版是可选的：build.sh 不出它（go build -o build/linux-<arch>/pxed ./cmd/pxed 自建），
# 放在产物目录里就一起装——它与界面版共用同一份 config.json，只是不能同时运行。
extra=()
if [[ -f $src/pxed ]]; then
    install_file "$src/pxed" "$app_dir/pxed"
    extra+=("$app_dir/pxed")
    installed+=("$app_dir/pxed")
fi

# 默认启动菜单：config.json 的 tftp_root 是 ./boot，钉住 cwd（Path=）之后就是 $app_dir/boot。
# 只在缺失时补，升级不覆盖用户改过的菜单。
if [[ -f $here/boot/menu.ipxe && ! -f $app_dir/boot/menu.ipxe ]]; then
    mkdir -p -- "$app_dir/boot"
    cp -- "$here/boot/menu.ipxe" "$app_dir/boot/menu.ipxe"
    printf '  默认菜单：%s\n' "$app_dir/boot/menu.ipxe"
fi

# 菜单项：名称、描述与译文都来自 viva.toml（tools/desktopfile 读 Viva 的 manifest 包），
# 这里只给安装后的绝对路径、窗口类与工作目录。
app_id=$(awk '
    /^\[/ { inapp = ($0 == "[app]") ; next }
    inapp && /^[[:space:]]*id[[:space:]]*=/ {
        line = $0
        sub(/^[^"]*"/, "", line)
        sub(/".*$/, "", line)
        print line
        exit
    }
' "$here/viva.toml")
[[ -n $app_id ]] || die 'viva.toml 的 [app] 里找不到 id'
desktop_name="$app_id.desktop"
desktop_new="$menu_dir/.$desktop_name.new"
go run ./tools/desktopfile \
    -C "$here" \
    -program "$app_dir/$app" \
    -icon "$app_dir/$app.png" \
    -wmclass "$app_id" \
    -path "$app_dir" >"$desktop_new"
chmod 644 "$desktop_new"
mv -f -- "$desktop_new" "$menu_dir/$desktop_name"
# 旧名字（按可执行文件名起的）清掉，免得菜单里重复。
rm -f -- "$app_dir/$app.desktop" "$menu_dir/$app.desktop"
installed+=("$menu_dir/$desktop_name")

# 菜单缓存不会自己发现新条目，不刷新的话要等下次登录。
if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$menu_dir" >/dev/null 2>&1 || true
fi
if command -v kbuildsycoca6 >/dev/null 2>&1; then
    kbuildsycoca6 --noincremental >/dev/null 2>&1 || true
elif command -v kbuildsycoca5 >/dev/null 2>&1; then
    kbuildsycoca5 --noincremental >/dev/null 2>&1 || true
fi

# setcap 需要 root：桌面会话里走 pkexec（弹系统认证框），没有桌面就只打印命令。
grant_cap() {
    local exe=$1
    if command -v getcap >/dev/null 2>&1 && getcap "$exe" 2>/dev/null | grep -q 'cap_net_bind_service=ep'; then
        return 0
    fi
    if command -v pkexec >/dev/null 2>&1 && [[ -n ${DISPLAY-}${WAYLAND_DISPLAY-} ]]; then
        pkexec setcap "$cap" "$exe" >/dev/null 2>&1 && return 0
    fi
    return 1
}

denied=()
for exe in "$app_dir/$app" ${extra[@]+"${extra[@]}"}; do
    grant_cap "$exe" || denied+=("$exe")
done

printf '已安装：%s\n' "$app_dir"
for file in ${installed[@]+"${installed[@]}"}; do
    printf '  %s\n' "${file#"$app_dir"/}"
done
printf '  菜单项：%s\n' "$menu_dir/$desktop_name"
# 普通用户绑 67 / 69 / 80 要这个能力：没授上就说明怎么补，而不是让安装失败。
if ((${#denied[@]})); then
    printf '\n提示：没能自动授权绑定特权端口（67 / 69 / 80）。手动补一次即可，也可用界面顶部的「一键授权」：\n'
    for exe in "${denied[@]}"; do
        printf '  sudo setcap %s %s\n' "$cap" "$exe"
    done
fi
