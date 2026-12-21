package runtime

import (
	"net/url"
	"os"
	"strconv"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/execution/brief"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/observability/telemetry"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

func (a *App) applyOptionalFeatures(d *pipeline.Deps) int {
	if EnvBool(os.Getenv, "EAIS_ENABLE_TELEMETRY") && a.Model != nil {
		if a.Telemetry == nil {
			a.Telemetry = telemetry.New(uuid.NewString(), a.Model.Name, providerHost(os.Getenv("EAIS_ANSWER_BASE_URL")), a.telemetryScrub)
		}
		d.Model = telemetry.Gateway{Inner: a.Model, Rec: a.Telemetry}
	}
	if !EnvBool(os.Getenv, "EAIS_ENABLE_WORKING_BRIEF") {
		return 0
	}
	bs, ok := any(a.Store).(interface{ BriefStore() brief.Persistence })
	if !ok {
		return 0
	}
	var pii brief.PIIChecker
	if a.DLP != nil {
		pii = a.DLP.HasPII
	}
	d.Brief = brief.NewService(bs.BriefStore(), pii)
	turns, _ := strconv.Atoi(os.Getenv("EAIS_BRIEF_HISTORY_TURNS"))
	return turns
}

func (a *App) telemetryScrub(s string) string {
	if a.DLP != nil {
		s, _ = a.DLP.Scrub(s)
	}
	return rolemask.Mask(s, false)
}

func providerHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}
