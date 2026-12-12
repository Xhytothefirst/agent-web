<#
.SYNOPSIS
    Windows 下的项目构建脚本（等价于 scripts/build.sh，额外包含 agent 编译与全局链接）。
    一命令构建分发产物：agent 编译并链接全局 -> nuxt generate -> 拷贝进 server/webdist/public -> 交叉编译 go build。

.DESCRIPTION
    构建机需要 pnpm / go 在 PATH 中（可用 mise 管理）。
    目标平台由 -Targets 决定，与构建机平台无关（依赖均为纯 Go，CGO_ENABLED=0 即可交叉编译）。

    全局链接说明：agent 子项目编译产物 dist/index.js 以 bin 名 agent-rpc 暴露，
    链接到 pnpm 全局后即可在任意目录直接执行 agent-rpc。
    pnpm 11 起移除了 `pnpm link --global`，脚本会自动探测能力并回退到 `pnpm add --global link:<abs path>`；
    需要 pnpm 全局 bin 目录在 PATH 中（首次使用可执行 `pnpm setup`）。

.PARAMETER Targets
    目标平台矩阵，默认 @('linux/amd64', 'windows/amd64')；新增平台往数组里加一项即可。

.PARAMETER SkipWeb
    跳过前端生成与拷贝，直接编译 Go（前端产物已就绪时使用，可大幅缩短构建时间）。

.PARAMETER SkipAgent
    跳过 agent 子项目编译与全局链接。

.PARAMETER SkipLink
    只跳过全局链接（仍编译 agent）。

.PARAMETER ForceLink
    即使已存在全局链接也重新链接。

.PARAMETER NoLdflags
    生成带符号信息的二进制，便于调试（默认 -s -w 裁剪）。

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\build.ps1

.EXAMPLE
    .\scripts\build.ps1 -Targets 'windows/amd64' -SkipWeb

.EXAMPLE
    .\scripts\build.ps1 -SkipLink
#>
[CmdletBinding()]
param(
    [string[]]$Targets = @('linux/amd64', 'windows/amd64'),
    [switch]$SkipWeb,
    [switch]$SkipAgent,
    [switch]$SkipLink,
    [switch]$ForceLink,
    [switch]$NoLdflags
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# [0] 切到仓库根目录（本脚本位于 scripts/ 下）
$repoRoot = Split-Path -Parent $PSScriptRoot
$total = 6
Push-Location $repoRoot
try {
    function Assert-Command([string]$Name) {
        if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
            throw "缺少命令 '$Name'，请先安装并确保其在 PATH 中（可参考 mise.toml）。"
        }
    }

    function Invoke-Step([int]$Index, [int]$Total, [string]$Title) {
        Write-Host ("==> [{0}/{1}] {2}" -f $Index, $Total, $Title) -ForegroundColor Cyan
    }

    # Windows PowerShell 5.1 下原生命令写 stderr 会转成 NativeCommandError 并抛异常，
    # 这里在局部把 EAP 降为 Continue，统一用退出码判成败。
    function Invoke-Checked([string]$Command, [string[]]$Arguments, [string]$FailMessage) {
        $ErrorActionPreference = 'Continue'
        & $Command @Arguments
        if ($LASTEXITCODE -ne 0) { throw "$FailMessage（退出码 $LASTEXITCODE）" }
    }

    function Get-NativeOutput([string]$Command, [string[]]$Arguments) {
        $ErrorActionPreference = 'Continue'
        return (& $Command @Arguments 2>$null)
    }

    # 返回 pnpm 全局已链接的 agent 包目录；未链接返回 $null
    function Get-GlobalAgentPath {
        $raw = Get-NativeOutput 'pnpm' @('list', '--global', '--depth', '0', '--json')
        if ($LASTEXITCODE -ne 0 -or -not $raw) { return $null }
        $text = ($raw | Out-String).Trim()
        if (-not $text) { return $null }
        try { $parsed = $text | ConvertFrom-Json } catch { return $null }

        foreach ($p in @($parsed)) {
            $names = $p.PSObject.Properties.Name
            if ($names -notcontains 'dependencies' -or -not $p.dependencies) { continue }
            if ($p.dependencies.PSObject.Properties.Name -notcontains 'agent') { continue }
            $dep = $p.dependencies.agent
            if (-not $dep -or -not $dep.path) { continue }
            # pnpm 12 会给全局路径加 \\?\ 长路径前缀
            $path = ($dep.path -replace '^\\\\\?\\', '')
            if (Test-Path -LiteralPath $path) { return $path }
        }
        return $null
    }

    # [1] agent 子项目编译（tsc -> dist/，并把 model_schema.json 一并带过去）
    if (-not $SkipAgent) {
        Assert-Command 'pnpm'
        Invoke-Step 1 $total 'pnpm --filter agent build'
        Invoke-Checked 'pnpm' @('--filter', 'agent', 'build') 'pnpm --filter agent build 失败'

        # [2] 链接到 pnpm 全局依赖，暴露 agent-rpc 命令
        if (-not $SkipLink) {
            Invoke-Step 2 $total 'pnpm link agent -> 全局依赖 (agent-rpc)'
            $agentDir = Join-Path $repoRoot 'agent'
            $agentEntry = Join-Path $agentDir 'dist/index.js'
            if (-not (Test-Path $agentEntry)) { throw "agent 编译产物不存在：$agentEntry" }

            # 只看形如盘符开头的行，避开 pnpm 的 WARN 等干扰输出
            $globalBin = (Get-NativeOutput 'pnpm' @('bin', '--global') | Where-Object { "$_" -match '^[A-Za-z]:\\' } | Select-Object -Last 1)
            $globalBin = if ($globalBin) { $globalBin.ToString().Trim() } else { '' }
            $shimCmd = if ($globalBin) { Join-Path $globalBin 'agent-rpc.cmd' } else { '' }

            # 已链接且指向的 dist 仍存在时跳过：全局链接是符号链接，重新编译即时生效，
            # 无需每次重链（pnpm 12 每次 add -g link: 会在全局落一份新的隔离目录）
            $alreadyLinked = $false
            if (-not $ForceLink) {
                $linkedPath = Get-GlobalAgentPath
                if ($linkedPath) {
                    $alreadyLinked = Test-Path -LiteralPath (Join-Path $linkedPath 'dist/index.js')
                }
            }

            if ($alreadyLinked) {
                Write-Host "      已存在全局链接，跳过（-ForceLink 可强制重链）：$shimCmd"
            }
            else {
                # pnpm >= 11 删除了 link --global 选项，用 --help 探测后回退
                $linkHelp = (Get-NativeOutput 'pnpm' @('link', '--help')) -join "`n"
                $legacyGlobalLink = $linkHelp -match '--global'

                Push-Location $agentDir
                try {
                    if ($legacyGlobalLink) {
                        Invoke-Checked 'pnpm' @('link', '--global') 'pnpm link --global 失败'
                    }
                    else {
                        # link: 保留符号链接语义（改动即时生效），且路径必须是 Windows 绝对路径
                        Invoke-Checked 'pnpm' @('add', '--global', "link:$agentDir") 'pnpm add --global link:agent 失败'
                    }
                }
                finally {
                    Pop-Location
                }
            }

            # 校验 shim 生成情况，顺带提示 PATH 配置
            $shim = if ($globalBin) { Get-ChildItem -LiteralPath $globalBin -Filter 'agent-rpc*' -Force -ErrorAction SilentlyContinue }
            if (-not $shim) {
                Write-Warning "未在全局 bin 目录（$globalBin）找到 agent-rpc，请检查 pnpm 全局配置。"
            }
            else {
                Write-Host ("      agent-rpc -> {0}" -f ($shim | ForEach-Object { $_.FullName } | Select-Object -First 1))
                $inPath = ($env:PATH -split [IO.Path]::PathSeparator) -contains $globalBin
                if (-not $inPath) {
                    Write-Warning "pnpm 全局 bin 目录不在 PATH 中，agent-rpc 无法直接调用；请执行 pnpm setup 后重开终端。"
                }
            }
        }
        else {
            Write-Host '==> [2/6] 已跳过 agent 全局链接 (-SkipLink)' -ForegroundColor Yellow
        }
    }
    else {
        Write-Host '==> [1/6][2/6] 已跳过 agent 编译与链接 (-SkipAgent)' -ForegroundColor Yellow
    }

    # [3] 前端静态产物
    if (-not $SkipWeb) {
        Assert-Command 'pnpm'
        Invoke-Step 3 $total 'pnpm --filter web generate'
        Invoke-Checked 'pnpm' @('--filter', 'web', 'generate') 'pnpm --filter web generate 失败'

        # [4] 拷进 server 目录树（go:embed 不能跨 ../ 引用）；先清空避免残留过期产物
        $webOut = Join-Path $repoRoot 'web/.output/public'
        $embedDir = Join-Path $repoRoot 'server/webdist/public'
        if (-not (Test-Path $webOut)) { throw "前端产物不存在：$webOut" }

        Invoke-Step 4 $total '同步静态产物到 server/webdist/public'
        if (Test-Path $embedDir) { Remove-Item -LiteralPath $embedDir -Recurse -Force }
        New-Item -ItemType Directory -Path $embedDir -Force | Out-Null
        # 用 -Force 枚举以包含隐藏文件（等价于 bash 的 `cp -r src/.`）
        Get-ChildItem -LiteralPath $webOut -Force |
            Copy-Item -Destination $embedDir -Recurse -Force
        # 保留占位文件，保证构建后裸编译仍可成功
        New-Item -ItemType File -Path (Join-Path $embedDir '.gitkeep') -Force | Out-Null
    }
    else {
        Write-Host '==> [3/6][4/6] 已跳过前端生成与拷贝 (-SkipWeb)' -ForegroundColor Yellow
    }

    # [5] 交叉编译矩阵
    Assert-Command 'go'
    $distDir = Join-Path $repoRoot 'dist'
    New-Item -ItemType Directory -Path $distDir -Force | Out-Null

    $ldflags = if ($NoLdflags) { '' } else { '-s -w' }
    $oldEnv = @{
        CGO_ENABLED = $env:CGO_ENABLED
        GOOS        = $env:GOOS
        GOARCH      = $env:GOARCH
    }

    try {
        foreach ($target in $Targets) {
            $parts = $target -split '/'
            if ($parts.Count -ne 2 -or [string]::IsNullOrWhiteSpace($parts[0]) -or [string]::IsNullOrWhiteSpace($parts[1])) {
                throw "非法的目标平台 '$target'，应形如 'windows/amd64'。"
            }
            $goos = $parts[0].Trim()
            $goarch = $parts[1].Trim()
            $ext = if ($goos -eq 'windows') { '.exe' } else { '' }
            $outFile = Join-Path $distDir "agent-web-$goos-$goarch$ext"

            Invoke-Step 5 $total "building dist/agent-web-$goos-$goarch$ext"
            $env:CGO_ENABLED = '0'
            $env:GOOS = $goos
            $env:GOARCH = $goarch

            $goArgs = @('build', '-trimpath')
            if ($ldflags) { $goArgs += @('-ldflags', $ldflags) }
            $goArgs += @('-o', $outFile, './server')

            Invoke-Checked 'go' $goArgs "go build ($goos/$goarch) 失败"
        }
    }
    finally {
        foreach ($key in $oldEnv.Keys) {
            if ($null -eq $oldEnv[$key]) {
                Remove-Item -Path "Env:$key" -ErrorAction SilentlyContinue
            }
            else {
                Set-Item -Path "Env:$key" -Value $oldEnv[$key]
            }
        }
    }

    # [6] 配置文件随产物分发：dist/ 即为可直接启动的分发目录
    Invoke-Step 6 $total '复制 config.yaml 到 dist/'
    Copy-Item -Path (Join-Path $repoRoot 'config.yaml') -Destination $distDir -Force

    Write-Host '==> done: dist/' -ForegroundColor Green
    Get-ChildItem -Path $distDir | Format-Table Name, @{ n = 'Size(MB)'; e = { '{0:N2}' -f ($_.Length / 1MB) } } -AutoSize | Out-String | Write-Host
}
finally {
    Pop-Location
}
