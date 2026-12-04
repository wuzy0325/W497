<#
.SYNOPSIS
    W497 六边形架构 import 方向校验脚本（PowerShell）。
    不依赖 golangci-lint，可作为 pre-commit hook 或手动运行。

.DESCRIPTION
    扫描 apps/desktop-wails/ 下所有 Go 文件，强制执行
    docs/design/Architecture-v1.md §1.3「依赖方向硬约束（零容忍）」：

      1. core/          禁止字节 I/O、框架、硬件驱动、adapters、application 导入
                        （格式描述结构体允许；仅禁止字节 I/O 包）
      2. ports/         仅接口定义（禁 os/net/serial/framework、禁 adapters、禁结构体方法）
      3. application/   禁止 adapters/* 导入、禁硬件驱动、禁文件 I/O、禁 UI 框架
                        组合根豁免：adapters/inbound/wails/、adapters/inbound/wsx/、main.go
      4. adapters/outbound/device/  仅协议翻译，禁领域算法关键字

    与 .golangci.yml 互补：depguard 处理 stdlib 包检查；
    本脚本处理跨层路径检查（application→adapters 等 depguard 难以统一匹配的规则）。

.PARAMETER Quiet
    抑制通过/失败汇总，仅打印违规。

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\validate-import-direction.ps1
#>
[CmdletBinding()]
param(
    [switch]$Quiet
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

# 项目根目录（脚本所在目录的上一级）
$workspaceRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
# 本项目 Go 代码全部位于 apps/desktop-wails/ 下
$goRoot = Join-Path $workspaceRoot "apps\desktop-wails"

if (-not (Test-Path $goRoot)) {
    Write-Host "ERROR: 未找到 Go 源码目录 $goRoot" -ForegroundColor Red
    exit 1
}

$errors = New-Object System.Collections.Generic.List[string]
$warnings = New-Object System.Collections.Generic.List[string]
$scannedFiles = 0

# ---- Helper: 从 Go 源码中提取 import 路径 ----
function Get-GoImports {
    param([string]$FileContent)
    $imports = New-Object System.Collections.Generic.List[string]
    # 行会被 Trim() 后再匹配，所以模式不能要求前导空白
    $groupPattern = '^(?:\w+\s+)?"([^"]+)"'
    $singlePattern = '^import\s+(?:\w+\s+)?"([^"]+)"'
    $inGroup = $false
    foreach ($line in $FileContent -split "`n") {
        $trimmed = $line.Trim()
        if ($trimmed -match '^import\s*\(') { $inGroup = $true; continue }
        if ($inGroup -and $trimmed -eq ')') { $inGroup = $false; continue }
        if ($inGroup -and $trimmed -match $groupPattern) {
            $imports.Add($matches[1])
        } elseif (-not $inGroup -and $trimmed -match $singlePattern) {
            $imports.Add($matches[1])
        }
    }
    return $imports
}

function Test-GoTestFile {
    param([string]$FileName)
    return $FileName -match '_test\.go$'
}

function Get-RelativePath {
    param([string]$FullPath)
    return $FullPath.Substring($workspaceRoot.Length + 1)
}

# ---- 收集所有 Go 文件（跳过 vendor / node_modules / .git / .wails / .task）----
$goFiles = Get-ChildItem -Path $goRoot -Filter "*.go" -Recurse -File -ErrorAction SilentlyContinue |
    Where-Object {
        $_.FullName -notmatch '[\\/](vendor|node_modules|\.git|\.wails|\.task)[\\/]'
    }

# ---- 组合根白名单 ----
# 依据 Architecture-v1.md §3.4 — 仅这些位置允许同时 import ports + adapters + application：
#   - main.go：Wails v3 入口，装配整个应用容器
#   - adapters/inbound/wails/：Wails binding services，组合 application usecase + ports
#   - adapters/inbound/wsx/：WebSocket Hub，订阅 EventBus 并广播
$compositionRootPatterns = @(
    '[\\/]apps[\\/]desktop-wails[\\/]main\.go$',
    '[\\/]adapters[\\/]inbound[\\/]wails[\\/]',
    '[\\/]adapters[\\/]inbound[\\/]wsx[\\/]'
)

function Test-IsCompositionRoot {
    param([string]$RelativePath)
    foreach ($pattern in $compositionRootPatterns) {
        if ($RelativePath -match $pattern) { return $true }
    }
    return $false
}

# ---- 逐文件规则检查 ----
foreach ($f in $goFiles) {
    $scannedFiles++
    $relPath = Get-RelativePath -FullPath $f.FullName
    $content = Get-Content -Path $f.FullName -Raw -ErrorAction SilentlyContinue
    if (-not $content) { continue }
    $imports = Get-GoImports -FileContent $content
    $isTest = Test-GoTestFile -FileName $f.Name
    $isCompRoot = Test-IsCompositionRoot -RelativePath $relPath

    # 规则 1：core/ — 禁止字节 I/O、框架、硬件、adapters、application
    # 依据：Architecture-v1.md §1.3 + §3.1
    if ($relPath -match '[\\/]core[\\/]') {
        $forbidden = @(
            @{ Pattern = '^os$';           Msg = 'core/ 禁止文件 I/O（格式结构体允许，字节 I/O 去 adapters）' },
            @{ Pattern = '^io$';            Msg = 'core/ 禁止 I/O' },
            @{ Pattern = '^io/fs$';         Msg = 'core/ 禁止文件系统操作' },
            @{ Pattern = '^net$';           Msg = 'core/ 禁止网络 I/O' },
            @{ Pattern = '^net/http$';      Msg = 'core/ 禁止 HTTP' },
            @{ Pattern = '^encoding/csv$';  Msg = 'core/ 禁止 CSV 字节写入；定义结构体即可' },
            @{ Pattern = '^encoding/json$'; Msg = 'core/ 禁止 JSON 序列化 I/O；仅定义结构体' },
            @{ Pattern = '^encoding/xml$';  Msg = 'core/ 禁止 XML 序列化 I/O' },
            @{ Pattern = 'github\.com/wailsapp';        Msg = 'core/ 禁止 UI 框架' },
            @{ Pattern = 'github\.com/tarm/serial';     Msg = 'core/ 禁止硬件驱动' },
            @{ Pattern = 'github\.com/jacobsa/go-serial'; Msg = 'core/ 禁止硬件驱动' },
            @{ Pattern = '/adapters/';      Msg = 'core/ 禁止依赖 adapters' },
            @{ Pattern = '/application/';   Msg = 'core/ 禁止依赖 application' }
        )
        foreach ($imp in $imports) {
            foreach ($rule in $forbidden) {
                if ($imp -match $rule.Pattern) {
                    $errors.Add("CORE:    $relPath -> $imp  ($($rule.Msg))")
                }
            }
        }
    }

    # 规则 2：ports/ — 仅接口定义
    # 依据：Architecture-v1.md §1.3 + §3.2
    if ($relPath -match '[\\/]ports[\\/]' -and -not $isTest) {
        $forbidden = @(
            @{ Pattern = '^os$';  Msg = 'ports/ 仅接口定义' },
            @{ Pattern = '^io$';  Msg = 'ports/ 仅接口定义' },
            @{ Pattern = '^net$'; Msg = 'ports/ 仅接口定义' },
            @{ Pattern = 'github\.com/tarm/serial'; Msg = 'ports/ 禁止硬件驱动' },
            @{ Pattern = 'github\.com/wailsapp';    Msg = 'ports/ 禁止 UI 框架' },
            @{ Pattern = '/adapters/';              Msg = 'ports/ 禁止依赖 adapters' }
        )
        foreach ($imp in $imports) {
            foreach ($rule in $forbidden) {
                if ($imp -match $rule.Pattern) {
                    $errors.Add("PORTS:   $relPath -> $imp  ($($rule.Msg))")
                }
            }
        }
        # 检测结构体方法定义（ports 必须只有 interface）
        # 排除 String() 方法：这是 fmt.Stringer 接口的标准实现，属于类型基础设施，
        # 不是业务逻辑方法。ports 层的枚举类型需要实现 String() 以便日志和调试。
        if ($content -match 'func\s+\([^)]+\)\s+(?!String\()\w+\(') {
            $errors.Add("PORTS:   $relPath 包含结构体方法定义（ports 仅允许 interface）")
        }
    }

    # 规则 3：application/ — 禁止 adapters、硬件、文件 I/O、UI 框架
    # 组合根豁免（它在 application 之外装配 adapters）
    # 测试文件豁免 os/adapters：测试可能需要真实 I/O 验证副作用，并组装 adapters 构造 SUT
    # 依据：Architecture-v1.md §1.3 + §3.3
    if ($relPath -match '[\\/]application[\\/]' -and -not $isCompRoot) {
        $forbidden = @(
            @{ Pattern = '/adapters/';              Msg = 'application/ 禁止导入 adapters；请在 adapters/inbound/wails/ 装配' },
            @{ Pattern = 'github\.com/tarm/serial'; Msg = 'application/ 必须通过 ports 访问硬件' },
            @{ Pattern = 'github\.com/jacobsa/go-serial'; Msg = 'application/ 必须通过 ports 访问硬件' },
            @{ Pattern = 'github\.com/wailsapp';    Msg = 'application/ 禁止 UI 框架' },
            @{ Pattern = '^os$';                    Msg = 'application/ 禁止文件 I/O；使用 ports 接口' },
            @{ Pattern = '^io$';                    Msg = 'application/ 禁止 I/O；使用 ports 接口' }
        )
        foreach ($imp in $imports) {
            foreach ($rule in $forbidden) {
                # 测试文件允许 os/io/adapters 以组装 SUT
                if ($isTest -and ($imp -match '^os$' -or $imp -match '^io$' -or $imp -match '/adapters/')) {
                    continue
                }
                if ($imp -match $rule.Pattern) {
                    $errors.Add("APP:     $relPath -> $imp  ($($rule.Msg))")
                }
            }
        }
    }

    # 规则 4：adapters/outbound/device/ — 仅协议翻译，禁领域算法关键字
    # 依据：Architecture-v1.md §1.3 — adapters/device 禁止包含领域逻辑，仅做协议翻译
    if ($relPath -match '[\\/]adapters[\\/]outbound[\\/]device[\\/]') {
        $domainKeywords = @(
            'AirDensity', 'VelocityFromDeltaP', 'Bernoulli',
            'PIDController', 'ComputePID',
            'TestTask', 'PointResult', 'TaskStatus'
        )
        foreach ($kw in $domainKeywords) {
            if ($content -match $kw) {
                $warnings.Add("ADAPTER-DEV: $relPath 包含领域关键字 '$kw'（adapters/device 应仅做协议翻译）")
            }
        }
    }
}

# ---- 输出 ----
if (-not $Quiet) {
    Write-Host "Import-direction scan: $scannedFiles Go files checked." -ForegroundColor Cyan
}

if ($warnings.Count -gt 0) {
    Write-Host ""
    Write-Host "Warnings (建议复查):" -ForegroundColor Yellow
    foreach ($w in $warnings) { Write-Host "  - $w" -ForegroundColor Yellow }
}

if ($errors.Count -gt 0) {
    Write-Host ""
    Write-Host "Import-direction check FAILED ($($errors.Count) 违规):" -ForegroundColor Red
    foreach ($e in $errors) { Write-Host "  - $e" -ForegroundColor Red }
    Write-Host ""
    Write-Host "依据见 docs/design/Architecture-v1.md §1.3「依赖方向硬约束」。" -ForegroundColor Cyan
    exit 1
}

if (-not $Quiet) {
    Write-Host "Import-direction check passed." -ForegroundColor Green
}
exit 0
