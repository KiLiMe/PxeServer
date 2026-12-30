#Requires -Version 7.0
[CmdletBinding()]
param(
    [switch]$Test,
    # 发行构建：Linux 才加上 tar.gz / deb / rpm / PKGBUILD（与 build.sh -p 等价）。
    # 默认只出能直接跑的那一份：Windows 是 build/PxeServer.exe，Linux 是 build/linux-<arch>/pxeserver。
    # Windows 没有分发包，-Package 对它无效。
    [switch]$Package,
    # 装到本机（仅 Linux 目标）：~/.local/opt/pxeserver 一份副本 + 菜单项，并授权绑定 67 / 69 / 80。
    # -Package 出的是分发包（装到系统目录由包管理器完成），两条路只能挑一条。
    [switch]$Install,
    [string]$Version,
    # 目标平台：windows 出单文件 PxeServer.exe；linux 默认出单文件 pxeserver，加 -Package 才出
    # tar.gz / deb / rpm / PKGBUILD。
    [ValidateSet('windows', 'linux')][string]$Target = 'windows',
    # 目标架构：默认跟随当前 go env GOARCH（Windows 上仍是 amd64）。
    [string]$Arch
)
$ErrorActionPreference = 'Stop'
# 脚本放在 Scripts/ 下，仓库根目录是它的上一级：所有相对路径都从 $root 出发。
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
$manifest = Join-Path $root 'viva.toml'
$appgo = Join-Path $root 'internal/app/app.go'
$originalManifest = $null
$originalApp = $null
try {
    # 旧版用 rsrc 生成本地图标资源；viva 自己写图标 / 版本 / manifest，留着旧 syso 会把它们盖掉。
    Get-ChildItem $root -Filter 'rsrc_windows_*.syso' -File | ForEach-Object {
        Remove-Item $_.FullName -Force
        Write-Host "已删除旧的图标资源：$($_.Name)"
    }
    # 界面文案的访问器（internal/locales/catalog_gen.go）是生成物：改完 *.json 忘了生成
    # 就会拿到旧文案，所以构建前总是重新生成一遍。
    & go run ./tools/localegen
    if ($LASTEXITCODE -ne 0) { throw '生成界面文案失败' }
    if ($Test) {
        & go vet ./...
        if ($LASTEXITCODE -ne 0) { throw 'go vet 失败' }
        & go test ./...
        if ($LASTEXITCODE -ne 0) { throw 'go test 失败' }
    }
    $out = [IO.Path]::GetFullPath((Join-Path $root 'build'))
    New-Item -ItemType Directory -Force $out | Out-Null
    # -Package 与 -Install 去向不同：前者是给人装的包，后者直接落到本机用户目录。
    if ($Install -and $Package) { throw '-Package 只出分发包，-Install 装到本机：只能挑一个' }
    if ($Install -and $Target -ne 'linux') { throw '-Install 只装 Linux 桌面：Windows 目标只出 exe' }
    $arch = if ($Arch) { $Arch } else { (& go env GOARCH).Trim() }
    # 版本号只写进发行物（Linux 包与界面「关于」）与 Windows 的资源：Linux 单文件构建用不上它。
    if ($Version -and $Target -eq 'linux' -and -not $Package) {
        Write-Host "提示：-Version 只用于 -Package（发行包），本次构建忽略版本号 $Version"
        $Version = $null
    }
    if ($Target -eq 'windows') {
        $output = Join-Path $out 'PxeServer.exe'
        # 正在跑的界面占着输出文件，Windows 会拒绝覆盖（或被截成半截）：先说清楚是哪个 PID。
        $busy = @(Get-Process -Name 'PxeServer' -ErrorAction SilentlyContinue | Where-Object {
            try { $_.Path -eq $output } catch { $false }
        })
        if ($busy.Count -gt 0) {
            throw "正在运行的 PxeServer.exe（PID $(($busy.Id) -join ', ')）占着 $output：先关掉它的窗口再构建"
        }
    }
    # 版本号两处来源必须一起改：viva.toml 进包元数据与 Windows 资源，
    # internal/app/app.go 的 var version 是界面显示的版本（没有构建期注入）。
    # 只在构建期间改写，结束后还原，工作区不留改动。
    # 参数可以是版本号，也可以直接给发版标签（v0.2.0）：去掉 v 前缀与 +构建信息。
    if ($Version) {
        $v = ($Version.TrimStart('v') -split '\+')[0]
        if ($v -notmatch '^\d+\.\d+\.\d+') { throw "版本号应以 X.Y.Z 开头，实际：$Version" }
        $originalManifest = Get-Content $manifest -Raw
        $originalApp = Get-Content $appgo -Raw
        if ($originalManifest -notmatch '(?m)^version\s*=\s*"[^"]*"') { throw 'viva.toml 里没有 version 字段' }
        if ($originalApp -notmatch '(?m)^var version = "[^"]*"') { throw 'internal/app/app.go 里没有 var version' }
        $manifestLine = 'version = "' + $v + '"'
        $appLine = 'var version = "' + $v + '"'
        Set-Content $manifest -Value ($originalManifest -replace '(?m)^version = "[^"]*"', $manifestLine) -Encoding utf8NoBOM -NoNewline
        Set-Content $appgo -Value ($originalApp -replace '(?m)^var version = "[^"]*"', $appLine) -Encoding utf8NoBOM -NoNewline
    }
    if ($Target -eq 'windows') {
        & go tool viva build --target windows --arch $arch -o $output
        if ($LASTEXITCODE -ne 0) { throw 'GUI 构建失败' }
        if (-not (Test-Path $output)) { throw "构建产物缺失：$output" }
        # exe 文件属性版本只有 Windows 读得出来；在 Linux 上交叉构建 windows/amd64 时留空。
        $fileVersion = (Get-Item $output).VersionInfo.FileVersion
        $suffix = if ($fileVersion) { "（exe 版本 $fileVersion）" } else { '' }
        Write-Host "构建完成：$output$suffix"
    } else {
        $dir = Join-Path $out "linux-$arch"
        New-Item -ItemType Directory -Force $dir | Out-Null
        $exePath = Join-Path $dir 'pxeserver'
        # 后端：默认 XCB 外壳，PXESERVER_LINUX_BACKEND=gtk 换 GTK3 外壳（与 build.sh 一致）。
        $extra = @()
        if ($env:PXESERVER_LINUX_BACKEND -eq 'gtk') {
            $extra = @('--tags', 'vivagtk')
        } elseif ($env:PXESERVER_LINUX_BACKEND -and $env:PXESERVER_LINUX_BACKEND -notin @('xcb', 'auto')) {
            throw "PXESERVER_LINUX_BACKEND 只支持 xcb、gtk 或 auto，实际：$env:PXESERVER_LINUX_BACKEND"
        }
        & go tool viva build --target linux --arch $arch @extra -o $exePath
        if ($LASTEXITCODE -ne 0) { throw 'GUI 构建失败' }
        if (-not (Test-Path $exePath)) { throw "构建产物缺失：$exePath" }
        if (-not $Package) {
            Write-Host "构建完成：$dir"
            Write-Host ('  {0,-44} {1,8:N0} KB' -f 'pxeserver', ((Get-Item $exePath).Length / 1KB))
            # 装到本机：与 build.sh -i 走同一个脚本，省得两边各写一套装法。
            if ($Install) {
                $bash = Get-Command bash -ErrorAction SilentlyContinue
                if (-not $bash) { throw '找不到 bash：-Install 只能在 Linux 上跑' }
                & $bash.Source (Join-Path $PSScriptRoot 'install-local.sh') $dir
                if ($LASTEXITCODE -ne 0) { throw '安装失败' }
            }
        } else {
            # 发行物：把刚编出的可执行文件交给 viva package（--program），一次产出
            # tar.gz / deb / rpm / PKGBUILD（+ .SRCINFO），全部留在 build/linux-<arch>/。
            & go tool viva package --target linux --arch $arch --format tar.gz,deb,rpm,pkgbuild --program $exePath -o $dir
            if ($LASTEXITCODE -ne 0) { throw '打包失败' }
            # 打包期授权：给 PKGBUILD 追加 post_install，有 dpkg-deb / rpmbuild 时顺带注入 deb 的
            # postinst 与 rpm 的 %post；缺工具时脚本自己跳过，不算失败。
            $bash = Get-Command bash -ErrorAction SilentlyContinue
            if ($bash) {
                & $bash.Source (Join-Path $PSScriptRoot 'patch-packages.sh') $dir
                if ($LASTEXITCODE -ne 0) { throw '打包期授权注入失败' }
            } else {
                Write-Host '跳过打包期授权注入：没找到 bash（PKGBUILD 的 post_install 因此不会加上）'
            }
            Write-Host "构建完成：$dir"
            Get-ChildItem $dir -File | ForEach-Object {
                Write-Host ('  {0,-44} {1,8:N0} KB' -f $_.Name, ($_.Length / 1KB))
            }
        }
    }
} finally {
    if ($null -ne $originalManifest) { Set-Content $manifest -Value $originalManifest -Encoding utf8NoBOM -NoNewline }
    if ($null -ne $originalApp) { Set-Content $appgo -Value $originalApp -Encoding utf8NoBOM -NoNewline }
    Pop-Location
}
