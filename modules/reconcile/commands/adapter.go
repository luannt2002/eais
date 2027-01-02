package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	reconcilestore "github.com/luannt2002/eais/modules/reconcile/store"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

func init() {
	module.RegisterCommandLoader(LoadDiscrepancyCommands)
}

type discrepancyAdapter struct {
	p *discrepancy.Pipeline
}

func (a discrepancyAdapter) Run(ctx context.Context, pr contracts.Principal, req module.CommandRequest, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64) module.CommandExecution {
	dreq := discrepancy.Request{
		CommandID:  req.CommandID,
		SubjectKey: req.SubjectKey,
		Metric:     req.Metric,
		Day:        req.Day,
	}
	out := a.p.Run(ctx, pr, dreq)
	vers := traces.Versions{Pack: packVersion, Code: codeVersion, Data: dataVersion}
	rec := discrepancy.NewRecord(dreq, out, pr, at, vers, elapsedMs)
	return module.CommandExecution{
		HTTPStatus: out.Result.HTTPStatus(),
		Payload:    out.Result,
		TraceID:    out.Result.TraceID,
		Cause:      out.Cause,
		Record:     rec,
	}
}

func (a discrepancyAdapter) Malformed(pr contracts.Principal, at time.Time, packVersion, codeVersion, dataVersion string, elapsedMs int64, badFields ...string) module.CommandExecution {
	out := a.p.Malformed(badFields...)
	vers := traces.Versions{Pack: packVersion, Code: codeVersion, Data: dataVersion}
	rec := discrepancy.NewRecord(discrepancy.Request{}, out, pr, at, vers, elapsedMs)
	return module.CommandExecution{
		HTTPStatus: out.Result.HTTPStatus(),
		Payload:    out.Result,
		TraceID:    out.Result.TraceID,
		Cause:      out.Cause,
		Record:     rec,
	}
}

func LoadDiscrepancyCommands(in module.CommandBuildInput) (module.CommandBundle, error) {
	cat, _ := in.Catalog.(*sourceoftruth.Catalog)
	tools, err := discrepancy.LoadToolsFS(in.FS, in.Label, in.Policy, cat)
	if err != nil {
		return module.CommandBundle{}, err
	}
	names := tools.Names()
	infos := make(map[string]module.CommandToolInfo, len(names))
	for _, n := range names {
		if t, ok := tools.Get(n); ok {
			infos[n] = module.CommandToolInfo{Name: t.Name, Capability: t.Capability, Metrics: t.Metrics}
		}
	}
	bundle := module.CommandBundle{
		Names:     names,
		Tools:     infos,
		Pipelines: map[string]module.CommandPipeline{},
	}
	var ts discrepancy.Store
	if ds, ok := in.Store.(discrepancy.Store); ok {
		ts = ds
	} else if tb, ok := in.Store.(pgtx.TenantTxBeginner); ok {
		ts = reconcilestore.NewPGTicketStore(tb)
	}
	if ts == nil {
		return bundle, nil
	}
	facts, _ := in.Facts.(sourceoftruth.Store)
	dir, _ := in.Directory.(entityresolution.Directory)
	for _, name := range names {
		tool, _ := tools.Get(name)
		p, err := discrepancy.New(discrepancy.Deps{
			Tenant:      in.Tenant,
			Location:    in.Location,
			Tool:        tool,
			Policy:      in.Policy,
			Catalog:     cat,
			Facts:       facts,
			Directory:   dir,
			Store:       ts,
			PackVersion: in.PackVersion,
			CodeVersion: in.CodeVersion,
			Now:         in.Now,
		})
		if err != nil {
			return module.CommandBundle{}, fmt.Errorf("lệnh %s: %w", name, err)
		}
		bundle.Pipelines[name] = discrepancyAdapter{p: p}
	}
	return bundle, nil
}
