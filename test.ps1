# 测试脚本
$ErrorActionPreference = "Stop"

Write-Host "=== k8s-event-watcher 本地测试 ===" -ForegroundColor Cyan

# 1. 检查 Go 环境
Write-Host "`n[1/4] 检查 Go 环境..." -ForegroundColor Yellow
$goVersion = go version
if ($LASTEXITCODE -ne 0) {
    Write-Host "错误: 未安装 Go，请先安装 Go 1.21+" -ForegroundColor Red
    exit 1
}
Write-Host "Go 版本: $goVersion" -ForegroundColor Green

# 2. 下载依赖
Write-Host "`n[2/4] 下载依赖..." -ForegroundColor Yellow
go mod tidy
if ($LASTEXITCODE -ne 0) {
    Write-Host "错误: 依赖下载失败" -ForegroundColor Red
    exit 1
}
Write-Host "依赖下载完成" -ForegroundColor Green

# 3. 编译项目
Write-Host "`n[3/4] 编译项目..." -ForegroundColor Yellow
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
go build -o k8s-event-watcher.exe ./cmd
if ($LASTEXITCODE -ne 0) {
    Write-Host "错误: 编译失败" -ForegroundColor Red
    exit 1
}
Write-Host "编译完成: k8s-event-watcher.exe" -ForegroundColor Green

# 4. 检查 kubeconfig
Write-Host "`n[4/4] 检查 kubeconfig..." -ForegroundColor Yellow
$kubeconfig = "C:\Users\cc987\Desktop\代码\golang\wfcq-test.config"
if (Test-Path $kubeconfig) {
    Write-Host "kubeconfig 文件存在" -ForegroundColor Green
} else {
    Write-Host "警告: kubeconfig 文件不存在: $kubeconfig" -ForegroundColor Yellow
}

Write-Host "`n=== 测试准备完成 ===" -ForegroundColor Cyan
Write-Host "运行程序:" -ForegroundColor White
Write-Host "  .\k8s-event-watcher.exe --config config.local.yaml" -ForegroundColor Gray
Write-Host "或直接运行:" -ForegroundColor White
Write-Host "  .\start.bat" -ForegroundColor Gray
