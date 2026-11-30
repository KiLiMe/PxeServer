#!/usr/bin/env bash
# Linux 构建入口（不需要 PowerShell）。默认出本机可运行的 App 目录（可执行文件 + .desktop +
# 图标 + .mygo-files），不造 deb / rpm / PKGBUILD / tar.gz；要发行物就加 -p/--package。
# 想把它装成用户级应用（~/.local/opt/pxeserver + 菜单项）就加 -i/--install。
# Windows 与 CI 走 Scripts/build.ps1；两边只共用一个约定——产物都留在 build/ 下。
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
out="$root/build"
config="$root/mygo.json"
backup=""
run_tests=0
package=0
install=0
version=""
arch=""

usage() {
    cat <<'EOF'
用法：Scripts/build.sh [选项]

不带 -p 时只做一件事：出本机可运行的 build/linux-<arch>/（pxeserver、.desktop、图标）。
加 -i 就顺手把它装到 ~/.local/opt/pxeserver 并配上菜单项。

  -p, --package         再加发行物：deb / rpm / PKGBUILD、带 install.sh 的 tar.gz
  -i, --install         构建后装到本机（~/.local/opt/pxeserver + 菜单项，并授权绑定 67 / 69 / 80）
  -t, --test            构建前跑 go vet ./... 与 go test ./...
  -v, --version X.Y.Z   与 -p 搭配：临时改写 mygo.json 的 version（包名与 metadata 按它生成），构建后还原
  -a, --arch ARCH       目标架构，默认跟随 go env GOARCH
  -h, --help            显示本帮助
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

# -p 出包（装到 /opt，能力由包管理器的 postinst 授权），-i 装到本机用户目录：两条去向不同的路。
if ((package)) && ((install)); then
    die '--package 只出分发包，--install 装到本机：只能挑一个'
fi

# 版本号只写进发行包（deb / rpm 的文件名与 metadata、exe 的资源）：单文件开发构建不碰它。
if [[ -n $version ]] && ((!package)); then
    printf '提示：-v 只用于 -p（发行包），这次构建忽略版本号 %s\n' "$version"
    version=""
fi

# 参数先校验完再干活：参数写错就别白白 generate 一遍。
# 参数可以是版本号，也可以直接给发版标签（v0.2.0-rc.1）：去掉 v 前缀与 +构建信息，
# 预发布后缀 -rc.1 由 mygo 自己按 "-" 切开。deb / rpm 的版本号同样来自 mygo.json。
if [[ -n $version ]]; then
    label=$version
    version=${version#v}
    version=${version%%+*}
    [[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+ ]] || die "版本号应以 X.Y.Z 开头，实际：$label"
    grep -qE '"version"[[:space:]]*:[[:space:]]*"[^"]*"' "$config" || die 'mygo.json 里没有 version 字段'
fi

# 版本号只在构建期间改写：无论成败都还原，工作区不留改动。
restore_config() {
    if [[ -n $backup && -f $backup ]]; then
        mv -f "$backup" "$config"
    fi
}
trap restore_config EXIT

# 旧版用 rsrc 生成本地图标资源；mygo 自己写图标 / 版本 / manifest，留着旧 syso 会把它们盖掉。
for syso in "$root"/rsrc_windows_*.syso; do
    [[ -e $syso ]] || continue
    rm -f "$syso"
    printf '已删除旧的图标资源：%s\n' "$(basename "$syso")"
done

# 界面文案的访问器（internal/locales/catalog_gen.go）是生成物：改完 *.json 忘了 generate 就会拿到旧文案。
go tool mygo generate

if ((run_tests)); then
    go vet ./...
    go test ./...
fi

arch=${arch:-$(go env GOARCH)}

dir="$out/linux-$arch"
mkdir -p "$dir"

if ((!package)); then
    # 本机开发构建：mygo 照旧出 App（可执行文件 + .desktop + 图标 + .mygo-files），
    # 但包装只有发版才用得上，当场删掉——目录里只留跑得起来的那一份。
    go tool mygo build -platform "linux/$arch" -skip-dmg -o "$out"
    [[ -f $dir/pxeserver ]] || die "构建产物缺失：$dir/pxeserver"
    rm -f "$dir"/*.deb "$dir"/*.rpm "$dir"/*.tar.gz "$dir"/*.install "$dir"/PKGBUILD "$dir"/install.sh
    # 多尺寸图标只用于包与桌面菜单，界面运行时读的是 pxeserver.png。
    for png in "$dir"/*-[0-9]*x[0-9]*.png; do
        if [[ -e $png ]]; then rm -f "$png"; fi
    done
    printf '构建完成：%s\n' "$dir"
    while IFS= read -r file; do
        [[ $(basename "$file") == .mygo-files ]] && continue
        printf '  %-44s %8d KB\n' "$(basename "$file")" $(($(stat -c %s "$file") / 1024))
    done < <(find "$dir" -maxdepth 1 -type f | sort)
    # 直接装到本机：装法与 wt-go 的 --install 一致（~/.local/opt + 菜单项），
    # 差别只在装完多一步授权——67 / 69 / 80 是特权端口。
    if ((install)); then
        printf '\n'
        bash "$root/Scripts/install-local.sh" "$dir"
    fi
    exit 0
fi

# 发行构建：构建前改写 mygo.json 的 version，trap 里还原。
if [[ -n $version ]]; then
    backup=$(mktemp)
    cp -f "$config" "$backup"
    sed -E "s/(\"version\"[[:space:]]*:[[:space:]]*)\"[^\"]*\"/\1\"$version\"/" "$backup" >"$config"
fi

# mygo 一次产出可执行文件 + .desktop + 图标 + deb / rpm / PKGBUILD / install.sh，
# 以及用 install.sh 装到 ~/.local 的 tar.gz，全部留在 build/linux-<arch>/。
go tool mygo build -platform "linux/$arch" -skip-dmg -o "$out"

[[ -f $dir/pxeserver ]] || die "构建产物缺失：$dir/pxeserver"

# 打包期授权：给 PKGBUILD 追加 post_install，装完就带特权端口能力；
# deb/rpm 要 dpkg-deb 与 rpmbuild，本机没有时它会自己跳过（CI 上会注入）。
bash "$root/Scripts/patch-packages.sh" "$dir"

printf '构建完成：%s\n' "$dir"
while IFS= read -r file; do
    [[ $(basename "$file") == .mygo-files ]] && continue
    printf '  %-44s %8d KB\n' "$(basename "$file")" $(($(stat -c %s "$file") / 1024))
done < <(find "$dir" -maxdepth 1 -type f | sort)
