package rag

import (
	"github.com/luannt2002/eais/intelligence/rag/audit"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"github.com/luannt2002/eais/intelligence/rag/parse"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
)

type (
	ModalityKind    = parse.ModalityKind
	MultimodalBlock = parse.MultimodalBlock

	TemporalFact      = ragchunk.TemporalFact
	TemporalFactStore = ragchunk.TemporalFactStore

	ScoreCalibrator        = retrieve.ScoreCalibrator
	IdentityCalibrator     = retrieve.IdentityCalibrator
	RelativePeakCalibrator = retrieve.RelativePeakCalibrator
	SigmoidLogitCalibrator = retrieve.SigmoidLogitCalibrator
	WorkspaceGlossary      = retrieve.WorkspaceGlossary
	CacheEpoch             = retrieve.CacheEpoch
	BoostRule              = retrieve.BoostRule
	BoostEngine            = retrieve.BoostEngine

	SanitizeReport = audit.SanitizeReport
	ChunkQuality   = audit.ChunkQuality
	Span           = audit.Span
	ChunkDiff      = audit.ChunkDiff
)

const (
	ModalityText    = parse.ModalityText
	ModalityTable   = parse.ModalityTable
	ModalityFormula = parse.ModalityFormula
	ModalityImage   = parse.ModalityImage
	ModalityChart   = parse.ModalityChart
	ModalityCode    = parse.ModalityCode

	GoogleKindSheet = parse.GoogleKindSheet
	GoogleKindDoc   = parse.GoogleKindDoc
	GoogleKindSlide = parse.GoogleKindSlide
	GoogleKindDrive = parse.GoogleKindDrive
)

var (
	BuildGoogleExportURL = parse.BuildGoogleExportURL
	CSVToMarkdown        = parse.CSVToMarkdown
	AttachContextBuffer  = parse.AttachContextBuffer

	NewTemporalFactStore = ragchunk.NewTemporalFactStore

	NewWorkspaceGlossary  = retrieve.NewWorkspaceGlossary
	DigestPrompt          = retrieve.DigestPrompt
	WithCacheEpoch        = retrieve.WithCacheEpoch
	CacheEpochFrom        = retrieve.CacheEpochFrom
	HistoryFenceDirective = retrieve.HistoryFenceDirective
	NewBoostEngine        = retrieve.NewBoostEngine

	SanitizeIngestText       = audit.SanitizeIngestText
	CleanTabularForEmbedding = audit.CleanTabularForEmbedding
	ScoreChunkQuality        = audit.ScoreChunkQuality
	CheckChunkCoverage       = audit.CheckChunkCoverage
	ComputeChunkDiff         = audit.ComputeChunkDiff
)
