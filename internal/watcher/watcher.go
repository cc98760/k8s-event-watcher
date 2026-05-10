package watcher

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"k8s-event-watcher/internal/config"
	"k8s-event-watcher/internal/storage"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/tools/clientcmd"
)

type EventWatcher struct {
	client     *kubernetes.Clientset
	store      *storage.EventStore
	cfg        *config.Config
	alertMgr   *AlertManager
	informer   cache.SharedIndexInformer
	stopCh     chan struct{}
}

func NewEventWatcher(cfg *config.Config) (*EventWatcher, error) {
	// 创建 K8s 客户端
	client, err := createK8sClient(cfg.Kubernetes.Kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create k8s client: %w", err)
	}

	// 创建存储
	store, err := storage.NewEventStore(cfg.Storage)
	if err != nil {
		return nil, fmt.Errorf("failed to create event store: %w", err)
	}

	// 创建告警管理器
	var alertMgr *AlertManager
	if cfg.Alertmanager.Enabled {
		alertMgr = NewAlertManager(cfg.Alertmanager)
	}

	return &EventWatcher{
		client:   client,
		store:    store,
		cfg:      cfg,
		alertMgr: alertMgr,
		stopCh:   make(chan struct{}),
	}, nil
}

func createK8sClient(kubeconfig string) (*kubernetes.Clientset, error) {
	var config *rest.Config
	var err error

	if kubeconfig != "" {
		// 使用 kubeconfig 文件
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
	} else {
		// 尝试 in-cluster 模式
		config, err = rest.InClusterConfig()
		if err != nil {
			// 回退到默认 kubeconfig
			config, err = clientcmd.BuildConfigFromFlags("", clientcmd.RecommendedHomeFile)
		}
	}

	if err != nil {
		return nil, err
	}

	return kubernetes.NewForConfig(config)
}

func (w *EventWatcher) Start(ctx context.Context) error {
	slog.Info("Starting event watcher")

	// 创建 informer
	var factory informers.SharedInformerFactory
	if w.cfg.Kubernetes.Namespace != "" {
		factory = informers.NewSharedInformerFactoryWithOptions(
			w.client,
			w.cfg.Kubernetes.SyncInterval,
			informers.WithNamespace(w.cfg.Kubernetes.Namespace),
		)
	} else {
		factory = informers.NewSharedInformerFactory(w.client, w.cfg.Kubernetes.SyncInterval)
	}

	w.informer = factory.Core().V1().Events().Informer()

	// 注册事件处理函数
	w.informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj interface{}) {
			if event, ok := obj.(*corev1.Event); ok {
				w.handleEvent(event)
			}
		},
		UpdateFunc: func(oldObj, newObj interface{}) {
			if event, ok := newObj.(*corev1.Event); ok {
				w.handleEvent(event)
			}
		},
	})

	// 启动 informer
	go w.informer.Run(w.stopCh)

	// 启动存储清理
	go w.store.StartCleanup(ctx, w.cfg.Storage.ParseRetention())

	// 等待缓存同步
	if !cache.WaitForCacheSync(w.stopCh, w.informer.HasSynced) {
		return fmt.Errorf("failed to sync informer cache")
	}

	slog.Info("Event watcher started successfully")

	// 等待停止信号
	<-ctx.Done()
	w.Stop()

	return nil
}

func (w *EventWatcher) Stop() {
	slog.Info("Stopping event watcher")
	close(w.stopCh)
}

func (w *EventWatcher) handleEvent(event *corev1.Event) {
	// 保存事件
	if err := w.store.Save(event); err != nil {
		slog.Error("Failed to save event", "error", err, "event", event.Name)
	}

	// 检查告警规则
	if w.alertMgr != nil {
		w.checkAlertRules(event)
	}
}

func (w *EventWatcher) checkAlertRules(event *corev1.Event) {
	for _, rule := range w.cfg.Rules {
		if !rule.Enabled {
			continue
		}

		if w.matchRule(event, rule) {
			w.alertMgr.SendAlert(event, rule)
		}
	}
}

func (w *EventWatcher) matchRule(event *corev1.Event, rule config.Rule) bool {
	// 检查事件类型
	if len(rule.Types) > 0 {
		matched := false
		for _, t := range rule.Types {
			if event.Type == t {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	// 检查资源类型
	if len(rule.InvolvedObjectKinds) > 0 {
		matched := false
		for _, kind := range rule.InvolvedObjectKinds {
			if event.InvolvedObject.Kind == kind {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	// 检查消息模式
	if len(rule.MessagePatterns) > 0 {
		matched := false
		for _, pattern := range rule.MessagePatterns {
			if containsSubstring(event.Message, pattern) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	return true
}

func containsSubstring(s, substr string) bool {
	return strings.Contains(s, substr)
}

// GetEventStore 获取事件存储实例
func (w *EventWatcher) GetEventStore() *storage.EventStore {
	return w.store
}

// ListEvents 查询事件
func (w *EventWatcher) ListEvents(namespace, eventType string, since time.Time) ([]corev1.Event, error) {
	return w.store.List(namespace, eventType, since)
}

// GetEvent 获取单个事件
func (w *EventWatcher) GetEvent(namespace, name string) (*corev1.Event, error) {
	return w.store.Get(namespace, name)
}

// DeleteOldEvents 删除旧事件
func (w *EventWatcher) DeleteOldEvents(olderThan time.Time) (int, error) {
	return w.store.DeleteOlderThan(olderThan)
}
