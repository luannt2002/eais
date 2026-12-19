package retrieve

import (
	"golang.org/x/sync/singleflight"

	"github.com/luannt2002/eais/core/contracts"
)

type retrievalFlightResult struct {
	evidence []contracts.Evidence
	report   contracts.RetrievalReport
}

type RetrievalFlight struct {
	group singleflight.Group
}

func (f *RetrievalFlight) Do(
	cache *RetrievalCache,
	tenant contracts.TenantID,
	key string,
	load func() ([]contracts.Evidence, contracts.RetrievalReport, error),
) ([]contracts.Evidence, contracts.RetrievalReport, error) {
	if cache != nil && key != "" {
		if ev, rep, ok := cache.Get(key); ok {
			return ev, rep, nil
		}
	}
	if f == nil || key == "" {
		ev, rep, err := load()
		if err == nil && cache != nil && key != "" {
			cache.Put(tenant, key, ev, rep)
		}
		return ev, rep, err
	}
	v, err, _ := f.group.Do(key, func() (any, error) {
		if cache != nil {
			if ev, rep, ok := cache.Get(key); ok {
				return retrievalFlightResult{evidence: ev, report: rep}, nil
			}
		}
		ev, rep, lerr := load()
		if lerr != nil {
			return nil, lerr
		}
		if cache != nil {
			cache.Put(tenant, key, ev, rep)
		}
		return retrievalFlightResult{evidence: cloneEvidenceSlice(ev), report: rep}, nil
	})
	if err != nil {
		return nil, contracts.RetrievalReport{}, err
	}
	res := v.(retrievalFlightResult)
	return cloneEvidenceSlice(res.evidence), res.report, nil
}
