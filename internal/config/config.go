package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Kubernetes   KubernetesConfig   `yaml:"kubernetes"`
	Storage      StorageConfig      `yaml:"storage"`
	Alertmanager AlertmanagerConfig `yaml:"alertmanager"`
	Rules        []Rule             `yaml:"rules"`
	Logging      LoggingConfig      `yaml:"logging"`
}

type KubernetesConfig struct {
	Kubeconfig   string        `yaml:"kubeconfig"`
	Namespace    string        `yaml:"namespace"`
	SyncInterval time.Duration `yaml:"sync_interval"`
}

type StorageConfig struct {
	DataDir        string        `yaml:"data_dir"`
	Retention      string        `yaml:"retention"`
	CleanupInterval time.Duration `yaml:"cleanup_interval"`
}

type AlertmanagerConfig struct {
	Enabled     bool              `yaml:"enabled"`
	URL         string            `yaml:"url"`
	Labels      map[string]string `yaml:"labels"`
	Annotations map[string]string `yaml:"annotations"`
}

type Rule struct {
	Name                 string            `yaml:"name"`
	Enabled              bool              `yaml:"enabled"`
	Types                []string          `yaml:"types"`
	InvolvedObjectKinds  []string          `yaml:"involved_object_kinds"`
	MessagePatterns      []string          `yaml:"message_patterns"`
	Labels               map[string]string `yaml:"labels"`
}

type LoggingConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	// 设置默认值
	if cfg.Kubernetes.SyncInterval == 0 {
		cfg.Kubernetes.SyncInterval = 30 * time.Second
	}
	if cfg.Storage.CleanupInterval == 0 {
		cfg.Storage.CleanupInterval = time.Hour
	}

	return &cfg, nil
}

// ParseRetention 解析保留周期字符串
func (s *StorageConfig) ParseRetention() time.Duration {
	if s.Retention == "" {
		return 7 * 24 * time.Hour // 默认1周
	}

	var value int
	var unit string
	if _, err := fmt.Sscanf(s.Retention, "%d%s", &value, &unit); err != nil {
		return 7 * 24 * time.Hour
	}

	switch unit {
	case "h":
		return time.Duration(value) * time.Hour
	case "d":
		return time.Duration(value) * 24 * time.Hour
	case "w":
		return time.Duration(value) * 7 * 24 * time.Hour
	default:
		return 7 * 24 * time.Hour
	}
}
