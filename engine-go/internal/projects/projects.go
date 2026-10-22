// Package projects 项目信息系统（多项目持久化，抄 DBAHealthCheck 交互范式）。
// 存储于 exe 同目录 projects.json：{_projectList, _lastProjectId}。
package projects

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func fmtID() string {
	return fmt.Sprintf("p%d", time.Now().UnixNano())
}

// Info 一个项目的封面信息。
type Info struct {
	ID         string `json:"id"`
	Name       string `json:"name"` // 项目名
	Client     string `json:"client"`
	Vendor     string `json:"vendor"`
	Inspector  string `json:"inspector"`
	Auditor    string `json:"auditor,omitempty"`    // 审核人（封面"审阅者"行）
	Brand      string `json:"brand,omitempty"`      // 内置品牌 ID
	CoverLogo  string `json:"coverLogo,omitempty"`  // 自定义封面 Logo
	HeaderLogo string `json:"headerLogo,omitempty"` // 自定义页头 Logo
	Logo       string `json:"logo,omitempty"`       // 旧版字段：按页头 Logo 兼容
}

// Store 多项目存储。
type Store struct {
	mu            sync.Mutex
	path          string
	ProjectList   []Info `json:"_projectList"`
	LastProjectID string `json:"_lastProjectId"`
}

// Load 从 exe 同目录读取（不存在则空库）。
func Load() *Store {
	exe, err := os.Executable()
	dir := "."
	if err == nil {
		dir = filepath.Dir(exe)
	}
	return LoadFrom(filepath.Join(dir, "projects.json"))
}

// LoadFrom 指定路径读取。
func LoadFrom(path string) *Store {
	s := &Store{path: path}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	return s
}

// Save 落盘。
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0644)
}

// List 项目清单。
func (s *Store) List() []Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Info{}, s.ProjectList...)
}

// Current 当前项目（无则空 Info）。
func (s *Store) Current() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.ProjectList {
		if p.ID == s.LastProjectID {
			return p
		}
	}
	return Info{}
}

// Upsert 新建或更新（ID 空则新建）。
func (s *Store) Upsert(p Info) Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = fmtID()
		s.ProjectList = append(s.ProjectList, p)
	} else {
		for i := range s.ProjectList {
			if s.ProjectList[i].ID == p.ID {
				s.ProjectList[i] = p
				break
			}
		}
	}
	s.LastProjectID = p.ID
	return p
}

// Delete 删除并处理当前项指向。
func (s *Store) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.ProjectList {
		if p.ID == id {
			s.ProjectList = append(s.ProjectList[:i], s.ProjectList[i+1:]...)
			break
		}
	}
	if s.LastProjectID == id {
		s.LastProjectID = ""
		if len(s.ProjectList) > 0 {
			s.LastProjectID = s.ProjectList[0].ID
		}
	}
}

// Select 切换当前项目。
func (s *Store) Select(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastProjectID = id
}
