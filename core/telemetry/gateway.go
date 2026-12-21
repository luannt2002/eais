package telemetry

import (
	"context"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

const UntaggedTask = "untagged"

type taskKey struct{}

func WithTask(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, taskKey{}, id)
}

func TaskFrom(ctx context.Context) string {
	if id, _ := ctx.Value(taskKey{}).(string); id != "" {
		return id
	}
	return UntaggedTask
}

type Gateway struct {
	Inner models.Gateway
	Rec   *Recorder
	Agent string
}

func (g Gateway) Generate(ctx context.Context, req models.Request) (contracts.Draft, error) {
	start := time.Now()
	d, err := g.Inner.Generate(ctx, req)
	in := req.Question
	if len(req.Evidence) > 0 {
		var b strings.Builder
		b.WriteString(in)
		for _, e := range req.Evidence {
			b.WriteString(e.Text)
		}
		in = b.String()
	}
	u := Usage{
		Reported:          d.Usage.InputTokens+d.Usage.OutputTokens > 0,
		InputTokens:       d.Usage.InputTokens,
		OutputTokens:      d.Usage.OutputTokens,
		CachedInputTokens: d.Usage.CacheRead,
	}
	agent := g.Agent
	if agent == "" {
		agent = "answer"
	}
	g.Rec.RecordCallFor(TaskFrom(ctx), 1, agent, "", "generate", u, in, d.Text, nil, time.Since(start))
	return d, err
}
