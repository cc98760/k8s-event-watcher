package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"k8s-event-watcher/internal/config"

	corev1 "k8s.io/api/core/v1"
)

type EventStore struct {
	dataDir string
	mu      sync.RWMutex
}

type EventRecord struct {
	Event     *corev1.Event `json:"event"`
	SavedAt   time.Time     `json:"saved_at"`
	ExpiresAt time.Time     `json:"expires_at"`
}

func NewEventStore(cfg config.StorageConfig) (*EventStore, error) {
	// 确保数据目录存在
	if err := os.MkdirAll(cfg.DataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	return &EventStore{
		dataDir: cfg.DataDir,
	}, nil
}

func (s *EventStore) Save(event *corev1.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	record := EventRecord{
		Event:   event,
		SavedAt: time.Now(),
	}

	// 构建文件路径: data_dir/namespace/event_name_timestamp.json
	namespaceDir := filepath.Join(s.dataDir, event.Namespace)
	if err := os.MkdirAll(namespaceDir, 0755); err != nil {
		return err
	}

	// 使用事件 UID 作为文件名，确保唯一性
	filename := fmt.Sprintf("%s_%d.json", event.UID, event.LastTimestamp.Unix())
	path := filepath.Join(namespaceDir, filename)

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

func (s *EventStore) Get(namespace, name string) (*corev1.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	namespaceDir := filepath.Join(s.dataDir, namespace)
	entries, err := os.ReadDir(namespaceDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		path := filepath.Join(namespaceDir, entry.Name())
		record, err := s.readRecord(path)
		if err != nil {
			continue
		}

		if record.Event.Name == name {
			return record.Event, nil
		}
	}

	return nil, fmt.Errorf("event not found: %s/%s", namespace, name)
}

func (s *EventStore) List(namespace, eventType string, since time.Time) ([]corev1.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var events []corev1.Event

	var namespaces []string
	if namespace != "" {
		namespaces = []string{namespace}
	} else {
		entries, err := os.ReadDir(s.dataDir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				namespaces = append(namespaces, entry.Name())
			}
		}
	}

	for _, ns := range namespaces {
		nsDir := filepath.Join(s.dataDir, ns)
		entries, err := os.ReadDir(nsDir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}

			path := filepath.Join(nsDir, entry.Name())
			record, err := s.readRecord(path)
			if err != nil {
				continue
			}

			// 过滤条件
			if eventType != "" && record.Event.Type != eventType {
				continue
			}
			if !since.IsZero() && record.Event.LastTimestamp.Time.Before(since) {
				continue
			}

			events = append(events, *record.Event)
		}
	}

	return events, nil
}

func (s *EventStore) DeleteOlderThan(olderThan time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0

	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		return 0, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		nsDir := filepath.Join(s.dataDir, entry.Name())
		files, err := os.ReadDir(nsDir)
		if err != nil {
			continue
		}

		for _, file := range files {
			if file.IsDir() {
				continue
			}

			path := filepath.Join(nsDir, file.Name())
			record, err := s.readRecord(path)
			if err != nil {
				continue
			}

			if record.Event.LastTimestamp.Time.Before(olderThan) {
				if err := os.Remove(path); err != nil {
					slog.Error("Failed to delete old event", "error", err, "path", path)
				} else {
					count++
				}
			}
		}
	}

	return count, nil
}

func (s *EventStore) readRecord(path string) (*EventRecord, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var record EventRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}

	return &record, nil
}

func (s *EventStore) StartCleanup(ctx context.Context, retention time.Duration) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			olderThan := time.Now().Add(-retention)
			count, err := s.DeleteOlderThan(olderThan)
			if err != nil {
				slog.Error("Failed to cleanup old events", "error", err)
			} else if count > 0 {
				slog.Info("Cleaned up old events", "count", count)
			}
		}
	}
}

// GetStats 获取存储统计信息
func (s *EventStore) GetStats() (map[string]interface{}, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := map[string]interface{}{
		"namespaces": make(map[string]int),
		"total":      0,
	}

	nsStats := stats["namespaces"].(map[string]int)
	total := 0

	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		nsDir := filepath.Join(s.dataDir, entry.Name())
		files, err := os.ReadDir(nsDir)
		if err != nil {
			continue
		}

		count := 0
		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ".json") {
				count++
			}
		}

		nsStats[entry.Name()] = count
		total += count
	}

	stats["total"] = total

	return stats, nil
}
