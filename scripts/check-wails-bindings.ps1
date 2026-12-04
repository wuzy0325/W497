[CmdletBinding()]
param(
    # stale 阈值（分钟）：backend 比 binding 新超过此值则警告，默认 60 分钟
    [int]$StaleMinutes = 60,
    [switch]$Quiet
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

# 项目根目录
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
# Wails backend services 在 adapters/inbound/wails/（不是 Wails v2 习惯的 backend/）
$backendDir = Join-Path $workspaceRoot "apps\desktop-wails\adapters\inbound\wails"
# Wails v3 binding 输出在 frontend/bindings/
$bindingDir = Join-Path $workspaceRoot "apps\desktop-wails\frontend\bindings"

$errors = New-Object System.Collections.Generic.List[string]
$warnings = New-Object System.Collections.Generic.List[string]

# Wails v3 不暴露给前端的方法名，binding 不会生成：
#   - Service 接口的 lifecycle 方法（ServiceName/ServiceStartup/ServiceShutdown/OnStartup/OnShutdown/OnDomReady）
#   - App 容器的 lifecycle 方法（Startup/Shutdown）——Wails v3 runtime 直接调用，不暴露给前端
$wailsLifecycleMethods = @(
    "ServiceName",
    "ServiceStartup",
    "ServiceShutdown",
    "OnStartup",
    "OnShutdown",
    "OnDomReady",
    "Startup",
    "Shutdown"
)

# 非Service文件白名单：这些文件中的 exported 方法不暴露给前端。
# app.go 是 App 应用容器（lifecycle + 内部 getter），不是前端可调用的 Service。
# 本项目前端 Service 都在 *_service.go 文件中，对应 frontend/bindings/<...>/<name>service.ts。
$nonServiceFiles = @(
    "app.go"
)

# ---- 1. 检查目录存在性 ----
if (-not (Test-Path $backendDir)) {
    Write-Host "ERROR: backend 目录不存在 $backendDir" -ForegroundColor Red
    exit 1
}
if (-not (Test-Path $bindingDir)) {
    Write-Host "ERROR: binding 目录不存在 $bindingDir" -ForegroundColor Red
    Write-Host "  首次构建请先在 apps/desktop-wails 运行：wails3 generate bindings" -ForegroundColor Yellow
    exit 1
}

if (-not $Quiet) {
    Write-Host "=== Wails Binding 一致性检查 ===" -ForegroundColor Cyan
    Write-Host "  backend:  $backendDir"
    Write-Host "  bindings: $bindingDir"
    Write-Host ""
}

# ---- 2. 提取 Go backend exported 方法名 ----
# 匹配形如：func (a *App) MethodName(  或  func (s *DeviceService) MethodName(
function Get-BackendMethods {
    param([string]$Dir)

    $methods = New-Object System.Collections.Generic.HashSet[string]
    $methodFiles = @{}

    Get-ChildItem -Path $Dir -Filter "*.go" -File | Where-Object {
        # 排除 _test.go
        -not $_.Name.EndsWith("_test.go") -and
        # 排除非 Service 文件（app.go 是应用容器，方法不暴露给前端）
        $_.Name -notin $nonServiceFiles
    } | ForEach-Object {
        $content = Get-Content $_.FullName -Raw
        $matches = [regex]::Matches($content, 'func\s+\(\w+\s+\*\w+\)\s+([A-Z]\w*)\s*\(')
        foreach ($m in $matches) {
            $methodName = $m.Groups[1].Value
            # 跳过 Wails lifecycle 方法（不暴露给前端）
            if ($methodName -in $wailsLifecycleMethods) {
                continue
            }
            [void]$methods.Add($methodName)
            $methodFiles[$methodName] = $_.Name
        }
    }

    return @{
        Methods = $methods
        Files = $methodFiles
    }
}

# ---- 3. 提取 binding JS/TS export function 名 ----
function Get-BindingExports {
    param([string]$Dir)

    $exports = New-Object System.Collections.Generic.HashSet[string]
    $exportFiles = @{}

    # 扫描所有 .js 和 .ts 文件（Wails v3 binding 在 frontend/bindings/<module>/adapters/inbound/wails/*.ts）
    Get-ChildItem -Path $Dir -Recurse -File | Where-Object {
        $_.Extension -in @(".js", ".ts") -and
        -not $_.Name.EndsWith(".d.ts") -and
        -not $_.Name.EndsWith(".test.ts") -and
        -not $_.Name.EndsWith(".test.js")
    } | ForEach-Object {
        $content = Get-Content $_.FullName -Raw
        # 匹配 export function MethodName(
        $matches = [regex]::Matches($content, 'export\s+function\s+([A-Z]\w*)\s*\(')
        foreach ($m in $matches) {
            $exportName = $m.Groups[1].Value
            [void]$exports.Add($exportName)
            $exportFiles[$exportName] = $_.FullName.Replace($Dir, "")
        }
    }

    return @{
        Exports = $exports
        Files = $exportFiles
    }
}

# ---- 4. 主检查 ----
$backendResult = Get-BackendMethods -Dir $backendDir
$bindingResult = Get-BindingExports -Dir $bindingDir

$backendMethods = $backendResult.Methods
$bindingExports = $bindingResult.Exports

if (-not $Quiet) {
    Write-Host "  backend exported 方法数: $($backendMethods.Count)"
    Write-Host "  binding export function 数: $($bindingExports.Count)"
}

# 4.1 缺失检查：backend 有但 binding 没有
$missingInBinding = $backendMethods | Where-Object { $_ -notin $bindingExports }
foreach ($m in $missingInBinding) {
    $sourceFile = $backendResult.Files[$m]
    $errors.Add("backend 方法 '$m' (定义在 $sourceFile) 在 binding 中缺失——需运行 'wails3 generate bindings -silent'")
}

# 4.2 多余检查：binding 有但 backend 没有（可能是改名后没重新生成）
$extraInBinding = $bindingExports | Where-Object { $_ -notin $backendMethods }
foreach ($m in $extraInBinding) {
    $bindingFile = $bindingResult.Files[$m]
    $warnings.Add("binding export '$m' (在 $bindingFile) 在 backend 中已不存在——可能是改名后未重新生成 binding")
}

# 4.3 stale 时间戳检查
$backendProdNewest = $null
$backendProdNewestFile = ""
Get-ChildItem -Path $backendDir -Filter "*.go" -File | Where-Object {
    -not $_.Name.EndsWith("_test.go")
} | ForEach-Object {
    if ($backendProdNewest -eq $null -or $_.LastWriteTime -gt $backendProdNewest) {
        $backendProdNewest = $_.LastWriteTime
        $backendProdNewestFile = $_.Name
    }
}

$bindingNewest = $null
$bindingNewestFile = ""
Get-ChildItem -Path $bindingDir -Recurse -File | Where-Object {
    $_.Extension -in @(".js", ".ts", ".d.ts")
} | ForEach-Object {
    if ($bindingNewest -eq $null -or $_.LastWriteTime -gt $bindingNewest) {
        $bindingNewest = $_.LastWriteTime
        $bindingNewestFile = $_.Name
    }
}

if ($backendProdNewest -and $bindingNewest) {
    $diffMinutes = ($backendProdNewest - $bindingNewest).TotalMinutes
    if ($diffMinutes -gt $StaleMinutes) {
        $warnings.Add("backend 生产代码 ($backendProdNewestFile @ $($backendProdNewest.ToString('yyyy-MM-dd HH:mm'))) 比 binding 最新文件 ($bindingNewestFile @ $($bindingNewest.ToString('yyyy-MM-dd HH:mm'))) 新 $([math]::Round($diffMinutes, 1)) 分钟——若改了方法签名需运行 'wails3 generate bindings -silent'")
    }
    if (-not $Quiet) {
        $status = if ($diffMinutes -gt $StaleMinutes) { "STALE 风险" } elseif ($diffMinutes -gt 0) { "略新" } else { "OK" }
        $color = if ($diffMinutes -gt $StaleMinutes) { "Yellow" } elseif ($diffMinutes -gt 0) { "DarkGray" } else { "Green" }
        Write-Host "  时间戳对比: $status (backend $([math]::Round($diffMinutes, 1)) 分钟 vs binding)" -ForegroundColor $color
    }
}

# ---- 5. 输出结果 ----
if (-not $Quiet) {
    Write-Host ""
}

if ($warnings.Count -gt 0) {
    Write-Host "=== 警告 ($($warnings.Count)) ===" -ForegroundColor Yellow
    foreach ($w in $warnings) {
        Write-Host "  WARN: $w" -ForegroundColor Yellow
    }
    Write-Host ""
}

if ($errors.Count -gt 0) {
    Write-Host "=== 错误 ($($errors.Count)) ===" -ForegroundColor Red
    foreach ($e in $errors) {
        Write-Host "  FAIL: $e" -ForegroundColor Red
    }
    Write-Host ""
    Write-Host "FAIL: 发现 binding 不一致，请在 apps/desktop-wails 目录运行：" -ForegroundColor Red
    Write-Host "      wails3 generate bindings -silent" -ForegroundColor Yellow
    exit 1
}

if ($warnings.Count -gt 0) {
    Write-Host "WARN: 存在 stale 风险或多余 binding，建议检查后重新生成" -ForegroundColor Yellow
    exit 0
}

Write-Host "OK: Wails binding 一致" -ForegroundColor Green
exit 0
