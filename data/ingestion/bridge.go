package ingestion

import (
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
)

func LoadDirectory(dir string, sm SourceMap) (entityresolution.MemoryDirectory, error) {
	entPath, err := safeUnderDir(dir, sm.EntitiesFile)
	if err != nil {
		return nil, err
	}
	ix, err := loadIndex(entPath, sm.EntityLists)
	if err != nil {
		return nil, err
	}
	out := make(entityresolution.MemoryDirectory, 0, len(ix.base))
	for _, e := range ix.base {
		if codes := ix.codes[e.ID]; codes != nil {
			aliases := append([]entityresolution.Alias(nil), e.Aliases...)
			for ns, code := range codes {
				aliases = append(aliases, entityresolution.Alias{Text: code, Source: ns})
			}
			e.Aliases = aliases
		}
		out = append(out, e)
	}
	return out, nil
}

func (r Result) Facts() sourceoftruth.MemoryStore {
	out := make(sourceoftruth.MemoryStore, 0, len(r.Observations))
	for _, o := range r.Observations {
		out = append(out, sourceoftruth.Fact{
			ID: o.Key, Metric: o.Metric, EntityID: o.Entity, OccurredOn: o.On, Value: o.Value,
			Source: sourceoftruth.Observation{ID: o.Key, SourceType: o.Source, SourceRef: o.Key, Raw: o.Raw, ObservedAt: o.SentAt, ReportedBy: o.Sender, Note: o.Note},
		})
	}
	return out
}
