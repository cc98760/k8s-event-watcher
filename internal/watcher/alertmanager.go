package watcher

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"k8s-event-watcher/internal/config"

	corev1 "k8s.io/api/core/v1"
)

type AlertManager struct {
	url         string
	labels      map[string]string
	annotations map[string]string
	client      *http.Client
}

func NewAlertManager(cfg config.AlertmanagerConfig) *AlertManager {
	return &AlertManager{
		url:         cfg.URL,
		labels:      cfg.Labels,
		annotations: cfg.Annotations,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type Alert struct {
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    time.Time         `json:"startsAt"`
	EndsAt      time.Time         `json:"endsAt,omitempty"`
}

func (am *AlertManager) SendAlert(event *corev1.Event, rule config.Rule) {
	alert := Alert{
		Labels:      make(map[string]string),
		Annotations: make(map[string]string),
		StartsAt:    event.LastTimestamp.Time,
	}

	// 添加基础标签
	for k, v := range am.labels {
		alert.Labels[k] = v
	}
	// 添加规则标签
	for k, v := range rule.Labels {
		alert.Labels[k] = v
	}
	// 添加事件信息标签
	alert.Labels["alertname"] = fmt.Sprintf("K8sEvent-%s", rule.Name)
	alert.Labels["namespace"] = event.Namespace
	alert.Labels["event_type"] = event.Type
	alert.Labels["resource_kind"] = event.InvolvedObject.Kind
	alert.Labels["resource_name"] = event.InvolvedObject.Name
	alert.Labels["reason"] = event.Reason

	// 添加注解
	for k, v := range am.annotations {
		alert.Annotations[k] = v
	}
	alert.Annotations["message"] = event.Message
	alert.Annotations["source_component"] = event.Source.Component
	alert.Annotations["source_host"] = event.Source.Host
	alert.Annotations["count"] = fmt.Sprintf("%d", event.Count)

	// 发送告警
	go func() {
		if err := am.send(context.Background(), []Alert{alert}); err != nil {
			slog.Error("Failed to send alert", "error", err, "event", event.Name)
		} else {
			slog.Info("Alert sent", "alertname", alert.Labels["alertname"], "event", event.Name)
		}
	}()
}

func (am *AlertManager) send(ctx context.Context, alerts []Alert) error {
	payload, err := json.Marshal(alerts)
	if err != nil {
		return fmt.Errorf("failed to marshal alerts: %w", err)
	}

	url := fmt.Sprintf("%s/api/v2/alerts", am.url)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := am.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("alertmanager returned non-2xx status: %d", resp.StatusCode)
	}

	return nil
}
