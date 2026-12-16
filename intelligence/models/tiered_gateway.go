package models

import (
	"context"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
)

const (
	DefaultMaxFastEvidence     = 2
	DefaultMaxFastContextRunes = 3500
	DefaultMinFastConfidence   = 0.75
)

type TieredGateway struct {
	Fast                Gateway
	Strong              Gateway
	MaxFastEvidence     int
	MaxFastContextRunes int
	MinFastConfidence   float64
}

func (g *TieredGateway) ShouldUseFast(req Request) bool {
	if g == nil || g.Fast == nil || req.ForceStrong {
		return false
	}
	if req.Hybrid || req.Expert || req.Secret {
		return false
	}
	maxRunes := g.MaxFastContextRunes
	if maxRunes <= 0 {
		maxRunes = DefaultMaxFastContextRunes
	}
	if req.RawPrompt {
		return utf8.RuneCountInString(req.Question) <= maxRunes
	}
	maxEv := g.MaxFastEvidence
	if maxEv <= 0 {
		maxEv = DefaultMaxFastEvidence
	}
	if len(req.Evidence) == 0 || len(req.Evidence) > maxEv {
		return false
	}
	minConf := g.MinFastConfidence
	if minConf <= 0 {
		minConf = DefaultMinFastConfidence
	}
	if top := req.Evidence[0].Confidence; top > 0 && top < minConf {
		return false
	}
	totalRunes := utf8.RuneCountInString(req.Question)
	for _, ev := range req.Evidence {
		totalRunes += utf8.RuneCountInString(ev.Text)
		if totalRunes > maxRunes {
			return false
		}
	}
	return true
}

func (g *TieredGateway) Generate(ctx context.Context, req Request) (contracts.Draft, error) {
	if g == nil || g.Strong == nil {
		if g != nil && g.Fast != nil {
			return g.Fast.Generate(ctx, req)
		}
		return contracts.Draft{}, contracts.Errorf(contracts.FaultCode, "tiered gateway: missing strong model")
	}
	if !g.ShouldUseFast(req) {
		return g.Strong.Generate(ctx, req)
	}
	draft, err := g.Fast.Generate(ctx, req)
	if err != nil || draft.Refused {
		return g.Strong.Generate(ctx, req)
	}
	draft.FastTier = true
	return draft, nil
}
