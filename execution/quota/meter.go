package quota

import (
	"math"
	"sync"
)

type ConsumeDecision struct {
	Allowed        bool
	Used           int64
	Quota          int64
	OverageCharged int64
	RemainingWall  int64
}

type QuotaConfig struct {
	MonthlyQuota int64
	OveragePrice int64
}

type Meter struct {
	mu      sync.Mutex
	usage   map[string]int64
	blocked map[string]int64
	wallets map[string]int64
}

func NewMeter() *Meter {
	return &Meter{
		usage:   make(map[string]int64),
		blocked: make(map[string]int64),
		wallets: make(map[string]int64),
	}
}

func (m *Meter) SetWalletBalance(tenantID string, balance int64) {
	m.mu.Lock()
	m.wallets[tenantID] = balance
	m.mu.Unlock()
}

func (m *Meter) BlockedCount(tenantID, period string) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.blocked[tenantID+"|"+period]
}

func (m *Meter) Consume(tenantID, period string, amount int64, cfg QuotaConfig) ConsumeDecision {
	if amount <= 0 {
		return ConsumeDecision{Allowed: true, Quota: cfg.MonthlyQuota}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := tenantID + "|" + period
	curUsed := m.usage[key]
	if amount > math.MaxInt64-curUsed {
		return m.blockDecision(tenantID, key, curUsed, cfg.MonthlyQuota)
	}
	nextUsed := curUsed + amount
	if cfg.MonthlyQuota <= 0 || nextUsed <= cfg.MonthlyQuota {
		m.usage[key] = nextUsed
		return ConsumeDecision{
			Allowed:       true,
			Used:          nextUsed,
			Quota:         cfg.MonthlyQuota,
			RemainingWall: m.wallets[tenantID],
		}
	}
	return m.chargeOverage(tenantID, key, curUsed, nextUsed, cfg)
}

func (m *Meter) chargeOverage(tenantID, key string, curUsed, nextUsed int64, cfg QuotaConfig) ConsumeDecision {
	if cfg.OveragePrice <= 0 {
		return m.blockDecision(tenantID, key, curUsed, cfg.MonthlyQuota)
	}
	overageUnits := nextUsed - max(curUsed, cfg.MonthlyQuota)
	if overageUnits > math.MaxInt64/cfg.OveragePrice {
		return m.blockDecision(tenantID, key, curUsed, cfg.MonthlyQuota)
	}
	cost := overageUnits * cfg.OveragePrice
	if m.wallets[tenantID] < cost {
		return m.blockDecision(tenantID, key, curUsed, cfg.MonthlyQuota)
	}
	m.wallets[tenantID] -= cost
	m.usage[key] = nextUsed
	return ConsumeDecision{
		Allowed:        true,
		Used:           nextUsed,
		Quota:          cfg.MonthlyQuota,
		OverageCharged: cost,
		RemainingWall:  m.wallets[tenantID],
	}
}

func (m *Meter) blockDecision(tenantID, key string, curUsed, monthlyQuota int64) ConsumeDecision {
	m.blocked[key]++
	return ConsumeDecision{
		Allowed:       false,
		Used:          curUsed,
		Quota:         monthlyQuota,
		RemainingWall: m.wallets[tenantID],
	}
}
