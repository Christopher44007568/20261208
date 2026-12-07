package store

import (
	"fmt"
	"sync"
	"time"

	"auditcanvas/internal/domain"
)

// Store 是进程内的线程安全数据存储。
type Store struct {
	mu        sync.RWMutex
	seq       int64
	Findings  map[string]*domain.Finding
	Evidence  map[string]*domain.Evidence
	Relations map[string]*domain.Relation
	Logs      []domain.ChangeLog
	Reviews   map[string]*domain.ReviewItem
	now       func() time.Time
}

func New() *Store {
	s := &Store{
		Findings:  map[string]*domain.Finding{},
		Evidence:  map[string]*domain.Evidence{},
		Relations: map[string]*domain.Relation{},
		Reviews:   map[string]*domain.ReviewItem{},
		now:       time.Now,
	}
	s.seed()
	return s
}

// NextID 生成带前缀的有序 ID。
func (s *Store) NextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

func (s *Store) Now() time.Time { return s.now().UTC() }

// Lock/RLock 供 service 在复合操作期间持锁。
func (s *Store) Lock()    { s.mu.Lock() }
func (s *Store) Unlock()  { s.mu.Unlock() }
func (s *Store) RLock()   { s.mu.RLock() }
func (s *Store) RUnlock() { s.mu.RUnlock() }

func (s *Store) seed() {
	now := s.Now()
	f1 := &domain.Finding{ID: "f-0001", Title: "超额报销审批", Description: "差旅费报销超出授权额度", Status: domain.FindingInReview, UpdatedAt: now, Revision: 1}
	f2 := &domain.Finding{ID: "f-0002", Title: "供应商资质缺失", Description: "入库供应商缺少营业执照附件", Status: domain.FindingPassed, UpdatedAt: now, Revision: 1}
	s.Findings[f1.ID] = f1
	s.Findings[f2.ID] = f2

	e1 := &domain.Evidence{
		ID: "e-0001", Name: "报销审批单扫描件", Status: domain.EvidenceActive, CurrentVersion: 1,
		Versions:  []domain.EvidenceVersion{{Version: 1, Content: "审批单 v1：额度 5000", Source: "OA 系统", Hash: "h1", CreatedAt: now}},
		CreatedAt: now,
	}
	e2 := &domain.Evidence{
		ID: "e-0002", Name: "供应商营业执照", Status: domain.EvidenceActive, CurrentVersion: 1,
		Versions:  []domain.EvidenceVersion{{Version: 1, Content: "营业执照 v1", Source: "招采平台", Hash: "h2", CreatedAt: now}},
		CreatedAt: now,
	}
	s.Evidence[e1.ID] = e1
	s.Evidence[e2.ID] = e2

	s.Relations["r-0001"] = &domain.Relation{ID: "r-0001", FindingID: "f-0001", EvidenceID: "e-0001", EvidenceVer: 1, Type: domain.RelationSupport, Note: "审批单显示超额", SourceEntry: "canvas", Active: true, CreatedAt: now, UpdatedAt: now}
	s.Relations["r-0002"] = &domain.Relation{ID: "r-0002", FindingID: "f-0002", EvidenceID: "e-0002", EvidenceVer: 1, Type: domain.RelationSupport, Note: "缺少附件", SourceEntry: "canvas", Active: true, CreatedAt: now, UpdatedAt: now}
	s.seq = 2
}
