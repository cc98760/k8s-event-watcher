# k8s-event-watcher

Kubernetes Events 监控告警工具，用于实时监听 K8s 集群事件、持久化存储、统计分析，并对接 Alertmanager 发送告警。

## 功能特性

- ✅ 实时监听 Kubernetes Events 事件
- ✅ 本地持久化存储事件数据（按命名空间组织）
- ✅ 可配置的保留周期（默认1周）
- ✅ **Web Dashboard 看板** - 可视化统计分析
- ✅ **REST API** - 事件查询与分析接口
- ✅ 对接 Alertmanager 发送告警
- ✅ 灵活的告警规则配置
- ✅ 支持 kubeconfig 和 in-cluster 两种模式
- ✅ 跨平台支持（Windows/Linux）
- ✅ 容器化部署支持

## 项目结构

```
k8s-event-watcher/
├── cmd/
│   ├── main.go           # 主程序入口
│   └── dashboard.html    # Web Dashboard 页面
├── internal/
│   ├── config/
│   │   └── config.go     # 配置管理
│   ├── watcher/
│   │   ├── watcher.go    # 事件监听器
│   │   └── alertmanager.go  # 告警管理器
│   └── storage/
│       └── storage.go    # 事件存储
├── deploy/
│   └── k8s.yaml          # K8s 部署清单
├── Dockerfile            # Docker 构建文件
├── config.yaml           # 配置文件模板
├── config.local.yaml     # 本地测试配置
└── go.mod                # Go 模块定义
```

## 本地开发

### 前置要求

- Go 1.21+
- Kubernetes 集群访问权限
- kubeconfig 文件

### 快速开始

1. **克隆项目**
   ```bash
   cd C:\golang\k8s-event-watcher
   ```

2. **下载依赖**
   ```bash
   go mod tidy
   ```

3. **修改配置**
   
   编辑 `config.yaml`，设置 kubeconfig 路径：
   ```yaml
   kubernetes:
     kubeconfig: "C:\\golang\\test.config"
   ```

4. **运行程序**
   ```bash
   go run ./cmd --config config.yaml --kubeconfig "C:\golang\test.config"
   ```

### 命令行参数

```bash
k8s-event-watcher [选项]

选项:
  --config string      配置文件路径 (默认: "config.yaml")
  --kubeconfig string  kubeconfig 文件路径 (覆盖配置文件)
  --version           显示版本信息
```

## 配置说明

### config.yaml

```yaml
# Kubernetes 配置
kubernetes:
  kubeconfig: ""           # kubeconfig 文件路径 (留空使用 in-cluster 模式)
  namespace: ""            # 监听的命名空间 (留空监听所有)
  sync_interval: 30s       # 事件同步间隔

# 存储配置
storage:
  data_dir: "./data/events"  # 数据存储目录
  retention: "1w"            # 保留周期 (h=小时, d=天, w=周)
  cleanup_interval: "1h"     # 清理检查间隔

# Alertmanager 配置
alertmanager:
  enabled: false             # 是否启用告警
  url: "http://localhost:9093"  # Alertmanager 地址
  labels:                    # 告警标签
    source: "k8s-event-watcher"
    env: "production"

# 告警规则
rules:
  - name: "warning-events"
    enabled: true
    types: ["Warning"]       # 事件类型
    labels:
      severity: "warning"
```

## Docker 构建

### 构建镜像

```bash
docker build -t k8s-event-watcher:latest .
```

### 运行容器

```bash
docker run -d \
  --name k8s-event-watcher \
  -v $(pwd)/config.yaml:/app/config.yaml \
  -v $(pwd)/data:/app/data \
  -p 8080:8080 \
  k8s-event-watcher:latest
```

## Kubernetes 部署

### 部署到集群

```bash
# 应用部署清单
kubectl apply -f deploy/k8s.yaml

# 查看状态
kubectl get pods -n k8s-event-watcher
kubectl logs -f -n k8s-event-watcher deployment/k8s-event-watcher
```

### 配置 Alertmanager

编辑 `deploy/k8s.yaml` 中的 ConfigMap，设置 Alertmanager 地址：

```yaml
alertmanager:
  enabled: true
  url: "http://alertmanager.monitoring:9093"
```

## Web Dashboard

启动程序后，访问 **http://localhost:8080** 打开 Dashboard 看板。

### 功能模块

| 模块 | 说明 |
|------|------|
| 📊 统计卡片 | 事件总数、Warning/Normal 数量、命名空间数 |
| 📈 时间线图 | 按分钟聚合的事件趋势曲线，识别事件爆发时段 |
| 🍩 分布图表 | 按命名空间分布、按类型分布、Top10 原因排行 |
| 📋 事件列表 | 分页表格，支持排序、搜索、类型过滤 |
| 🔍 筛选器 | 命名空间、时间范围（1h/6h/1d/3d/1w）|
| 🔄 自动刷新 | 30秒轮询更新 |

### 截图示例

```
┌─────────────────────────────────────────────────────────────┐
│  📡 K8s Event Watcher          [命名空间▼] [时间▼] [刷新]  │
├─────────────────────────────────────────────────────────────┤
│  事件总数: 96    Warning: 23    Normal: 73    命名空间: 5    │
├─────────────────────────────────────────────────────────────┤
│  📈 事件时间线                                              │
│  [折线图显示事件随时间分布]                                  │
├──────────────┬──────────────┬───────────────────────────────┤
│ 🏷️ 按命名空间 │ ⚡ 按类型    │ 🔥 Top 原因                    │
│ [环形图]     │ [环形图]     │ [横向柱状图]                   │
├──────────────┴──────────────┴───────────────────────────────┤
│  📋 事件列表                    [类型▼] [搜索...]            │
│  类型 | 命名空间 | 资源类型 | 资源名称 | 原因 | 时间 | 消息  │
│  ─────────────────────────────────────────────────────────  │
│  Warning | istio-system | HPA | istiod | Failed... | ...   │
│  Normal | default | Namespace | kube-public | Synced | ...   │
└─────────────────────────────────────────────────────────────┘
```

## REST API

### 查询接口

| 端点 | 说明 | 参数 |
|------|------|------|
| `GET /api/v1/events` | 查询事件列表 | `namespace`, `type`, `since`, `limit` |
| `GET /api/v1/events/{ns}/{name}` | 查询单个事件 | - |
| `GET /api/v1/stats` | 存储统计 | - |
| `GET /api/v1/analysis` | 聚合分析数据 | `namespace`, `type`, `since` |

### 参数说明

- `namespace` - 按命名空间过滤
- `type` - 事件类型：`Warning` 或 `Normal`
- `since` - 时间范围：相对时间（`1h`, `30m`, `2d`, `1w`）或绝对时间（`2026-01-01`）
- `limit` - 返回数量限制

### 示例

```bash
# 查看统计
curl http://localhost:8080/api/v1/stats

# 查询最近1小时的 Warning 事件
curl "http://localhost:8080/api/v1/events?type=Warning&since=1h"

# 按命名空间过滤
curl "http://localhost:8080/api/v1/events?namespace=istio-system&limit=10"

# 获取聚合分析数据（供看板使用）
curl "http://localhost:8080/api/v1/analysis?since=1d"
```

### 响应示例

**GET /api/v1/stats**
```json
{
  "total": 96,
  "namespaces": {
    "default": 33,
    "istio-system": 20,
    "kube-system": 12,
    "kubedoor": 30,
    "kubesphere-system": 1
  }
}
```

**GET /api/v1/analysis**
```json
{
  "total": 96,
  "by_namespace": { "default": 33, "istio-system": 20 },
  "by_type": { "Normal": 73, "Warning": 23 },
  "by_kind": { "Pod": 32, "Namespace": 18, "HPA": 20 },
  "top_reasons": [
    { "key": "Synced", "value": 32 },
    { "key": "FailedGetResourceMetric", "value": 18 }
  ],
  "timeline": [
    { "key": "2026-05-10 16:13", "value": 42 },
    { "key": "2026-05-10 16:14", "value": 4 }
  ]
}
```

### 健康检查

- `GET /health` - 健康检查
- `GET /ready` - 就绪检查
- `GET /metrics` - 指标端点 (可集成 Prometheus)

## 告警规则示例

### 监听所有 Warning 事件

```yaml
rules:
  - name: "warning-events"
    enabled: true
    types: ["Warning"]
    labels:
      severity: "warning"
```

### 监听特定资源类型

```yaml
rules:
  - name: "pod-events"
    enabled: true
    types: ["Warning"]
    involved_object_kinds: ["Pod"]
    labels:
      severity: "warning"
```

### 监听包含特定关键字的事件

```yaml
rules:
  - name: "critical-events"
    enabled: true
    types: ["Normal"]
    message_patterns:
      - "failed"
      - "error"
      - "killed"
      - "evicted"
    labels:
      severity: "critical"
```

## 存储结构

事件以 JSON 格式存储在本地文件系统，按命名空间组织：

```
data/events/
├── default/
│   ├── event-2026-05-10T16-13-03.json
│   └── ...
├── istio-system/
│   └── ...
├── kube-system/
│   └── ...
└── metadata.json       # 元数据索引
```

## 跨平台兼容性

- **Windows**: 直接运行或使用 Docker Desktop
- **Linux**: 直接运行或使用 Docker/Kubernetes
- **容器化**: 支持 AMD64 架构

## 开发建议

1. 本地开发使用 `--kubeconfig` 参数指定 kubeconfig 文件
2. 生产环境使用 in-cluster 模式（留空 kubeconfig）
3. 根据集群规模调整 `sync_interval` 和资源限制
4. 定期检查存储空间使用情况
5. 使用 Dashboard 看板实时监控事件状态

## 快速验证

```bash
# 构建
go build -o k8s-event-watcher.exe ./cmd

# 运行（使用本地配置）
./k8s-event-watcher.exe --config config.local.yaml

# 打开浏览器访问 Dashboard
# http://localhost:8080
```

## License

MIT
