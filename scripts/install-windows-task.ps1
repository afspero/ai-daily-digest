<#
.SYNOPSIS
    一键编译 Go 程序并注册 Windows 定时任务（每天早上 08:30 自动采集并发送双轨日报）。
.EXAMPLE
    powershell -ExecutionPolicy Bypass -File .\scripts\install-windows-task.ps1 -RunTime "08:30"
#>
param(
    [string]$TaskName = "AI-Daily-Paper-Industry-Digest",
    [string]$RunTime = "08:30"
)

$ErrorActionPreference = "Stop"
$ProjectRoot = Split-Path -Parent $PSScriptRoot
$BinPath = Join-Path $ProjectRoot "bin\daily-digest.exe"

Write-Host "1. 正在编译 Go 二进制文件..." -ForegroundColor Cyan
Push-Location $ProjectRoot
New-Item -ItemType Directory -Force -Path (Join-Path $ProjectRoot "bin") | Out-Null
go build -o $BinPath ./cmd/daily-digest
Pop-Location

Write-Host "2. 正在注册 Windows 计划任务 [$TaskName]，每日 $RunTime 执行..." -ForegroundColor Cyan
$Action = New-ScheduledTaskAction -Execute $BinPath -Argument "run --force" -WorkingDirectory $ProjectRoot
$Trigger = New-ScheduledTaskTrigger -Daily -At $RunTime
$Settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -StartWhenAvailable

Register-ScheduledTask -TaskName $TaskName -Action $Action -Trigger $Trigger -Settings $Settings -Force | Out-Null
Write-Host "✅ 注册完成！可在 Windows「任务计划程序」中查看或右键立即运行测试。" -ForegroundColor Green
