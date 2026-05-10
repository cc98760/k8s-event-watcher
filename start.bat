@echo off
REM 本地开发启动脚本 - Windows

echo Starting k8s-event-watcher...

REM 设置 kubeconfig 路径
set KUBECONFIG=C:\Users\cc987\Desktop\代码\golang\wfcq-test.config

REM 启动程序
go run ./cmd --config config.yaml --kubeconfig "%KUBECONFIG%"
