package store

import (
	"fmt"
	"sync"
	"time"

	"multidim-query-builder/internal/builder"
)

type Store struct {
	mu    sync.Mutex
	items []builder.SavedQuery
}

func New() *Store {
	return &Store{items: []builder.SavedQuery{}}
}

func (s *Store) Save(request builder.SaveRequest) builder.SavedQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	saved := builder.SavedQuery{
		ID:               fmt.Sprintf("sq_%d_%04d", now.UnixNano(), len(s.items)+1),
		Name:             request.Name,
		Query:            request.Query,
		ResultCount:      request.ResultCount,
		Total:            request.Total,
		SelectedRecordID: request.SelectedRecordID,
		CreatedAt:        now,
	}
	if saved.Name == "" {
		saved.Name = "未命名查询"
	}
	s.items = append([]builder.SavedQuery{saved}, s.items...)
	return saved
}

func (s *Store) List() []builder.SavedQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]builder.SavedQuery, len(s.items))
	copy(result, s.items)
	return result
}

func (s *Store) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for index, item := range s.items {
		if item.ID == id {
			s.items = append(s.items[:index], s.items[index+1:]...)
			return true
		}
	}
	return false
}
