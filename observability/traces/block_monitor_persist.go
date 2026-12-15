package traces

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func NewPersistentBlockMonitor(path string, maxPerTenant int) *BlockMonitor {
	m := NewBlockMonitor(maxPerTenant)
	p := strings.TrimSpace(path)
	if p == "" {
		return m
	}
	m.persistPath = p
	m.loadFromDisk()
	return m
}

func (m *BlockMonitor) loadFromDisk() {
	if m.persistPath == "" {
		return
	}
	f, err := os.Open(m.persistPath)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev BlockEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil || ev.TenantID == "" || ev.TraceID == "" {
			continue
		}
		m.upsertInMemory(ev)
	}
}

func (m *BlockMonitor) upsertInMemory(ev BlockEvent) {
	list := m.byTen[ev.TenantID]
	for i := range list {
		if list[i].TraceID == ev.TraceID {
			list[i] = ev
			m.byTen[ev.TenantID] = list
			return
		}
	}
	list = append([]BlockEvent{ev}, list...)
	if len(list) > m.maxSize {
		list = list[:m.maxSize]
	}
	m.byTen[ev.TenantID] = list
}

func (m *BlockMonitor) appendToDisk(ev BlockEvent) {
	if m.persistPath == "" {
		return
	}
	if dir := filepath.Dir(m.persistPath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o750)
	}
	f, err := os.OpenFile(m.persistPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if raw, err := json.Marshal(ev); err == nil {
		_, _ = f.Write(append(raw, '\n'))
	}
}
