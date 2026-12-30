#!/usr/bin/env bash
# Linux 构建入口（不需要 PowerShell）。默认出本机可运行的 build/linux-<arch>/pxeserver；
# 要发行物（tar.gz / deb / rpm / PKGBUILD）加 -p/--package；
# 想把它装成用户级应用（~/.local/opt/pxeserver + 菜单项）就加 -i/--install。
# Windows 与 CI 走 Scripts/build.ps1；两边只共用一个约定——产物都留在 build/ 下。
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
out="$root/build"
manifest="$root/viva.toml"
appgo="$root/internal/app/app.go"
version_backup_viva=""
version_backup_app=""
run_tests=0
package=0
install=0
version=""
arch=""

usage() {
    cat <<'EOF'
用法：Scripts/build.sh [选项]

不带 -p 时只做一件事：出本机可运行的 build/linux-<arch>/pxeserver。
加 -i 就顺手把它装到 ~/.local/opt/pxeserver 并配上菜单项。

  -p, --package         再加发行物：tar.gz / deb / rpm / PKGBUILD（装完自动授权绑定 67 / 69 / 80）
  -i, --install         构建后装到本机（~/.local/opt/pxeserver + 菜单项，并授权绑定 67 / 69 / 80）
  -t, --test            构建前跑 go vet ./... 与 go test ./...
  -v, --version X.Y.Z   与 -p 搭配：临时改写 viva.toml 与 internal/app/app.go 的版本号，构建后还原
  -a, --arch ARCH       目标架构，默认跟随 go env GOARCH
  -h, --help            显示本帮助

环境变量 PXESERVER_LINUX_BACKEND=gtk 选 GTK3 外壳（X11 与 Wayland 都走它）；
不设或 xcb 用默认的 XCB 外壳（Wayland 桌面经 XWayland 运行）。
EOF
}

die() {
    printf '错误：%s\n' "$1" >&2
    exit 1
}

while (($#)); do
    case $1 in
    -p | --package) package=1 ;;
    -i | --install) install=1 ;;
    -t | --test) run_tests=1 ;;
    -v | --version)
        version=${2-}
        [[ -n $version ]] || die "$1 需要一个版本号，如 0.2.0"
        shift
        ;;
    -a | --arch)
        arch=${2-}
        [[ -n $arch ]] || die "$1 需要一个架构，如 amd64"
        shift
        ;;
    -h | --help)
        usage
        exit 0
        ;;
    *)
        usage >&2
        die "未知参数：$1"
        ;;
    esac
    shift
done

cd "$root"

# -p 出包（装到系统目录，能力由包里的 postinst 授权），-i 装到用户目录：两条去向不同的路。
if ((package)) && ((install)); then
    die '--package 只出分发包，--install 装到本机：只能挑一个'
fi

# 版本号只写进发行包（deb / rpm / tar.gz / PKGBUILD 与界面「关于」的版本）：
# 开发构建不碰它。
if [[ -n $version ]] && ((!package)); then
    printf '提示：-v 只用于 -p（发行包），这次构建忽略版本号 %s\n' "$version"
    version=""
fi

# 参数先校验完再干活：参数写错就别白白构建一遍。
# 参数可以是版本号，也可以直接给发版标签（v0.2.0-rc.1）：去掉 v 前缀与 +构建信息。
if [[ -n $version ]]; then
    label=$version
    version=${version#v}
    version=${version%%+*}
    [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+ ]] || die "版本号应以 X.Y.Z 开头，实际：$label"
    grep -qE '^version = "[^"]*"' "$manifest" || die 'viva.toml 里没有 version 字段'
    grep -qE '^var version = "[^"]*"' "$appgo" || die 'internal/app/app.go 里没有 var version'
fi

# 版本号只在构建期间改写：无论成败都还原，工作区不留改动。
restore_versions() {
    if [[ -n $version_backup_viva && -f $version_backup_viva ]]; then
        mv -f "$version_backup_viva" "$manifest"
    fi
    if [[ -n $version_backup_app && -f $version_backup_app ]]; then
        mv -f "$version_backup_app" "$appgo"
    fi
}
trap restore_versions EXIT

# 界面文案的访问器（internal/locales/catalog_gen.go）是生成物：改完 *.json 忘了生成就会拿到旧文案。
go run ./tools/localegen

if ((run_tests)); then
    go vet ./...
    go test ./...
fi

arch=${arch:-$(go env GOARCH)}
dir="$out/linux-$arch"
mkdir -p "$dir"
# 先清掉上一次构建的产物，免得目录里混进过期的包。
rm -f "$dir"/pxeserver "$dir"/*.deb "$dir"/*.rpm "$dir"/*.tar.gz "$dir"/PKGBUILD "$dir"/.SRCINFO "$dir"/*.install

tags=()
backend=${PXESERVER_LINUX_BACKEND:-xcb}
if [[ $backend == gtk ]]; then
    tags=(-tags vivagtk)
elif [[ $backend != xcb && $backend != auto ]]; then
    die "PXESERVER_LINUX_BACKEND 只支持 xcb、gtk 或 auto，实际：$backend"
fi

build_exe() {
    go tool viva build --target linux --arch "$arch" "${tags[@]}" -o "$dir/pxeserver"
    [[ -f $dir/pxeserver ]] || die "构建产物缺失：$dir/pxeserver"
}

if ((!package)); then
    # 本机开发构建：就一个可执行文件，包装只有发版才用得上。
    build_exe
    printf '构建完成：%s\n' "$dir"
    printf '  %-44s %8d KB\n' pxeserver $(($(stat -c %s "$dir/pxeserver") / 1024))
    # 直接装到本机：装法与 wt-go 的 --install 一致（~/.local/opt + 菜单项），
    # 差别只在装完多一步授权——67 / 69 / 80 是特权端口。
    if ((install)); then
        printf '\n'
        bash "$root/Scripts/install-local.sh" "$dir"
    fi
    exit 0
fi

# 发行构建：构建前改写 viva.toml 与 app.go 的 version，trap 里还原。
if [[ -n $version ]]; then
    version_backup_viva=$(mktemp)
    version_backup_app=$(mktemp)
    cp -f "$manifest" "$version_backup_viva"
    cp -f "$appgo" "$version_backup_app"
    sed -E "s/^version = \"[^\"]*\"/version = \"$version\"/" "$version_backup_viva" >"$manifest"
    sed -E "s/^var version = \"[^\"]*\"/var version = \"$version\"/" "$version_backup_app" >"$appgo"
fi

# 先编出可执行文件，再把它交给 viva package（--program）：包里的程序与本地这份逐字节一致，
# 也省得打包时再编一遍。
build_exe
go tool viva package --target linux --arch "$arch" --format tar.gz,deb,rpm,pkgbuild --program "$dir/pxeserver" -o "$dir"

# 打包期授权：给 PKGBUILD 追加 post_install，装完就带特权端口能力；
# deb/rpm 要 dpkg-deb 与 rpmbuild，本机没有时它会自己跳过（CI 上会注入）。
bash "$root/Scripts/patch-packages.sh" "$dir"

printf '构建完成：%s\n' "$dir"
while IFS= read -r file; do
    printf '  %-44s %8d KB\n' "$(basename "$file")" $(($(stat -c %s "$file") / 1024))
done < <(find "$dir" -maxdepth 1 -type f | sort)
