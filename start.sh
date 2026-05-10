#!/bin/bash
# 本地开发启动脚本 - Linux/Mac

echo "Starting k8s-event-watcher..."

# 设置 kubeconfig 路径 (根据实际情况修改)
export KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"

# 启动程序
go run ./cmd --config config.yaml --kubeconfig "$KUBECONFIG"
