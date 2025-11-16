package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type LinkStatus string

const (
	StatusUnknown   LinkStatus = "unknown"
	StatusAvailable LinkStatus = "available"
	StatusFailed    LinkStatus = "unavailable"
)

type Link struct {
	URL           string     `json:"url"`
	Status        LinkStatus `json:"status"`
	LastCheckedAt time.Time  `json:"last_checked_at"`
}

type Batch struct {
	ID        int       `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Links     []Link    `json:"links"`
}

type createLinksRequest struct {
	Links []string `json:"links"`
}

type createLinksResponse struct {
	LinksNum int    `json:"links_num"`
	Results  []Link `json:"results"`
}

type reportRequest struct {
	LinksNum []int `json:"links_num"`
}

type Storage struct {
	mu      sync.RWMutex
	nextID  int
	batches map[int]*Batch
	path    string
}

type storageFile struct {
	NextID  int            `json:"next_id"`
	Batches map[int]*Batch `json:"batches"`
	SavedAt time.Time      `json:"saved_at"`
}

// LoadStorage загружает состояние из файла. Если файла нет — создает пустое хранилище.
func LoadStorage(path string) (*Storage, error) {
	s := &Storage{
		batches: make(map[int]*Batch),
		nextID:  1,
		path:    path,
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}

	var file storageFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}

	if file.Batches == nil {
		file.Batches = make(map[int]*Batch)
	}

	s.batches = file.Batches
	if file.NextID > 0 {
		s.nextID = file.NextID
	}
	if s.nextID == 0 {
		s.nextID = 1
	}

	return s, nil
}

// Save сохраняет состояние в JSON-файл атомарно (через временный файл и rename).
func (s *Storage) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	tmp := storageFile{
		NextID:  s.nextID,
		Batches: s.batches,
		SavedAt: time.Now(),
	}

	data, err := json.MarshalIndent(tmp, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}

	return os.Rename(tmpPath, s.path)
}

// AddBatch добавляет новый батч со ссылками.
func (s *Storage) AddBatch(links []Link) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id := s.nextID
	s.nextID++

	b := &Batch{
		ID:        id,
		CreatedAt: time.Now(),
		Links:     links,
	}

	s.batches[id] = b

	// Сохраняем синхронно. В проде можно было бы делать async с очередью, но тут так проще.
	if err := s.saveLocked(); err != nil {
		return nil, err
	}

	return b, nil
}

// GetBatch возвращает батч по ID.
func (s *Storage) GetBatch(id int) (*Batch, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	b, ok := s.batches[id]
	return b, ok
}

// GetBatches возвращает батчи по списку ID (только существующие).
func (s *Storage) GetBatches(ids []int) []*Batch {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*Batch
	for _, id := range ids {
		if b, ok := s.batches[id]; ok {
			result = append(result, b)
		}
	}
	return result
}

// Внутренний вариант Save, ожидающий уже взятый write-lock.
func (s *Storage) saveLocked() error {
	tmp := storageFile{
		NextID:  s.nextID,
		Batches: s.batches,
		SavedAt: time.Now(),
	}

	data, err := json.MarshalIndent(tmp, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}

	return os.Rename(tmpPath, s.path)
}
