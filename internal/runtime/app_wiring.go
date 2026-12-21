package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/internal/packloader"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

type quarantineLoader interface {
	LoadWithQuarantine(ctx context.Context, info pgstore.LoadInfo, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []rag.Document, quarantine []pgstore.QuarantineRecord) (int, error)
}

var (
	_ quarantineLoader             = (*pgstore.Store)(nil)
	_ pipeline.ConversationHistory = (*pgstore.PGConversationHistory)(nil)
)

func NewConversationHistory(st Store) (pipeline.ConversationHistory, error) {
	if pgSt, ok := any(st).(*pgstore.Store); ok {
		return pgstore.NewPGConversationHistory(pgSt)
	}
	return pipeline.NewMemoryHistory(RewriteTurns), nil
}

func (a *App) configureRewriter(packPath string) error {
	if os.Getenv("EAIS_REWRITE_PROVIDER") == "" {
		return nil
	}
	if a.RT.KnowledgeFallback == "" {
		a.Log.Warn("EAIS_REWRITE_PROVIDER đặt nhưng pack không bật knowledge_fallback: lớp viết lại TẮT", "pack", packPath)
		return nil
	}
	r, err := models.NewRewriter(models.ServiceFromEnv("REWRITE"))
	if err != nil {
		return fmt.Errorf("cấu hình viết lại câu hỏi (EAIS_REWRITE_*): %w", err)
	}
	hist, err := NewConversationHistory(a.Store)
	if err != nil {
		return fmt.Errorf("cấu hình lịch sử hội thoại: %w", err)
	}
	a.Rewriter, a.History = MeteredRewriter{Inner: r}, hist
	a.Log.Warn("BẬT viết lại câu hỏi: câu hỏi + các lượt hỏi đáp trước của cùng hội thoại (có chữ trích tài liệu) gửi ra dịch vụ ngoài")
	return nil
}

func (a *App) configureVision(packPath string) error {
	if os.Getenv("EAIS_VISION_PROVIDER") == "" {
		return nil
	}
	v, err := models.NewVision(models.ServiceFromEnv("VISION"))
	if err != nil {
		return fmt.Errorf("cấu hình phân tích ảnh (EAIS_VISION_*): %w", err)
	}
	a.Vision = &MeteredVision{Inner: v, Name: v.Name()}
	a.Log.Info("BẬT node phân tích ảnh (Vision/OCR)", "pack", packPath, "model", v.Name())
	return nil
}

func (a *App) configureAudio(packPath string) error {
	if os.Getenv("EAIS_AUDIO_PROVIDER") == "" {
		return nil
	}
	aud, err := models.NewAudio(models.ServiceFromEnv("AUDIO"))
	if err != nil {
		return fmt.Errorf("cấu hình phân tích âm thanh (EAIS_AUDIO_*): %w", err)
	}
	a.Audio = &MeteredAudio{Inner: aud, Name: aud.Name()}
	a.Log.Info("BẬT node chuyển âm thanh (Audio Transcriber)", "pack", packPath, "model", aud.Name())
	return nil
}

func commandStoreOf(st Store) discrepancy.Store {
	switch s := any(st).(type) {
	case discrepancy.Store:
		return s
	case pgstore.TenantTxBeginner:
		return pgstore.NewPGTicketStore(s)
	}
	return nil
}

func (a *App) TenantID() string { return a.RT.Meta.Tenant }

func (a *App) TenantDir() string { return filepath.Join(a.DataRoot, a.TenantID()) }

func (a *App) SetAsk(dv string) {
	knowledge := WrapKnowledgeWithGlossary(a.Store, contracts.TenantID(a.TenantID()), a.RT.PackVersion, a.RT.Meta.Glossary)
	if ecfg, err := LoadEnterpriseRAGConfig(os.Getenv); err == nil {
		ecfg = ApplyTenantRAGOverrides(ecfg, a.RAGOverrides)
		knowledge = WrapKnowledgeWithCRAG(knowledge, ecfg, a.Rewriter)
	}
	knowledge = WrapDiverseRetriever(knowledge)
	var leakBase *guardrails.LeakBaseline
	if a.RT != nil && a.RT.Meta.Prompt != nil && a.RT.Meta.Prompt.Role != "" {
		leakBase = guardrails.CompileLeakBaseline(nil, []string{a.RT.Meta.Prompt.Role})
	}
	d := pipeline.Deps{Directory: a.Store, Facts: a.Store, Knowledge: knowledge, Model: a.Model, Vision: a.Vision,
		Audio: a.Audio, FileExtractor: ingestion.NewAttachmentExtractor(), ToolExecutor: NewCatalogToolExecutor(a.Store),
		StructuredQuery: NewProjectDBExecutor(a.Store, a.Model),
		DataVersion:     dv, Now: a.Clock, Rewriter: a.Rewriter, History: a.History, DLP: a.DLP, LeakBaseline: leakBase}
	briefTurns := a.applyOptionalFeatures(&d)
	if name := a.RT.KnowledgeFallback; name != "" {
		d.IntentFallback = pipeline.KnowledgeProbeFor(knowledge, name, a.RT.KnowledgeMinCover)
	}
	a.ask.Store(&pipeline.Ask{RT: a.RT, Deps: d, DocsOnly: a.DocsOnly, GroundedFallback: a.RT.Meta.AnswerModel, BriefHistoryTurns: briefTurns})
}

func (a *App) Ask() *pipeline.Ask { return a.ask.Load() }

func (a *App) DataVersionNow() string { return a.ask.Load().Deps.DataVersion }

func (a *App) LoadedVersion(ctx context.Context, tenant contracts.TenantID) (string, error) {
	l := ledgerOf(a.Store)
	if l == nil {
		return a.DataVersionNow(), nil
	}
	rec, err := l.LatestLoad(contracts.WithTenant(ctx, tenant))
	switch {
	case errors.Is(err, pgstore.ErrNotFound), err == nil && rec.DataVersion == "":
		return DataVersionNone, nil
	case err != nil:
		return "", err
	}
	return rec.DataVersion, nil
}

func (a *App) AskFor(dv string) *pipeline.Ask {
	k := *a.ask.Load()
	k.Deps.DataVersion = dv
	return &k
}

func (a *App) Now() time.Time {
	if a.Clock != nil {
		return a.Clock().In(a.RT.Location)
	}
	return a.RT.Now()
}

func (a *App) Versions(dv string) traces.Versions {
	return traces.Versions{Pack: a.RT.PackVersion, Code: BuildRevision(), Data: dv}
}

func parseClock(cfg Config, rt *packloader.Runtime) (func() time.Time, error) {
	switch cfg.Now {
	case "":
		return nil, nil
	case "world":
		w, err := LoadWorld(cfg.World)
		if err != nil {
			return nil, err
		}
		ref, err := time.ParseInLocation("2006-01-02", w.ReferenceDate, rt.Location)
		if err != nil {
			return nil, fmt.Errorf("world %s: reference_date %q: %w", cfg.World, w.ReferenceDate, err)
		}
		t := ref.Add(10 * time.Hour)
		return func() time.Time { return t }, nil
	}
	t, err := time.Parse(time.RFC3339, cfg.Now)
	if err != nil {
		return nil, fmt.Errorf("-now %q: muốn rỗng, \"world\" hoặc RFC3339: %w", cfg.Now, err)
	}
	return func() time.Time { return t }, nil
}

func DataVersion(dir string) (string, error) {
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return "", contracts.Label(contracts.Infra("data_dir"), fmt.Errorf("thư mục dữ liệu %s không có hoặc không phải thư mục", dir))
	}
	var lines []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		lines = append(lines, filepath.ToSlash(rel)+"\x00"+hex.EncodeToString(h.Sum(nil)))
		return nil
	})
	if err != nil {
		return "", contracts.Label(contracts.Infra("data_dir"), err)
	}
	if len(lines) == 0 {
		return "", contracts.Label(contracts.Infra("data_dir"), fmt.Errorf("thư mục dữ liệu %s rỗng", dir))
	}
	sort.Strings(lines)
	h := sha256.New()
	for _, l := range lines {
		io.WriteString(h, l+"\n")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func LoadIDOf(dataVersion, packVersion, codeVersion string) string {
	sum := sha256.Sum256([]byte(dataVersion + "\n" + packVersion + "\n" + codeVersion))
	return "load-" + hex.EncodeToString(sum[:8])
}

type IngestReport struct {
	LoadID        string   `json:"load_id"`
	DataVersion   string   `json:"data_version"`
	PackVersion   string   `json:"pack_version"`
	Observations  int      `json:"observations"`
	Documents     int      `json:"documents"`
	Quarantined   int      `json:"quarantined"`
	NewQuarantine int      `json:"quarantine_new"`
	Held          int      `json:"held"`
	Holds         []string `json:"holds,omitempty"`
	KeptPublished []string `json:"kept_published,omitempty"`
	Vectors       string   `json:"vectors,omitempty"`
	ElapsedMs     int64    `json:"elapsed_ms"`
}

func (a *App) Ingest(ctx context.Context) (IngestReport, error) {
	t0 := time.Now()
	tenantID, dir := a.TenantID(), a.TenantDir()
	before, err := DataVersion(dir)
	if err != nil {
		return IngestReport{}, err
	}
	var res ingestion.Result
	var directory entityresolution.MemoryDirectory
	if !a.DocsOnly {
		if res, err = ingestion.Ingest(ctx, dir, a.RT, a.sm, ingestion.PdfToText{}); err != nil {
			return IngestReport{}, err
		}
		if directory, err = ingestion.LoadDirectory(dir, a.sm); err != nil {
			return IngestReport{}, err
		}
	}
	docs, err := rag.LoadMarkdown(filepath.Join(dir, "docs"), tenantID)
	if err != nil {
		return IngestReport{}, err
	}
	if a.DocsOnly && len(docs) == 0 {
		return IngestReport{}, contracts.Errorf(contracts.FaultData, fmt.Sprintf("pack chỉ tài liệu nhưng %s không có tài liệu .md nào — không nạp, để kho cũ không bị thay bằng rỗng", filepath.Join(dir, "docs")))
	}
	if a.AfterRead != nil {
		a.AfterRead()
	}
	after, err := DataVersion(dir)
	if err != nil {
		return IngestReport{}, err
	}
	if after != before {
		return IngestReport{}, contracts.Errorf(contracts.FaultData, "dữ liệu nguồn đổi trong lúc nạp; chạy lại")
	}
	rep := IngestReport{
		LoadID:       LoadIDOf(before, a.RT.PackVersion, BuildRevision()),
		DataVersion:  before,
		PackVersion:  a.RT.PackVersion,
		Observations: len(res.Observations),
		Documents:    len(docs),
		Quarantined:  len(res.Quarantined),
	}
	recs := make([]pgstore.QuarantineRecord, 0, len(res.Quarantined))
	for _, q := range res.Quarantined {
		recs = append(recs, pgstore.QuarantineRecord{Key: q.Key, Source: q.Source, Reason: q.Reason, Detail: q.Detail})
	}
	tctx := contracts.WithTenant(ctx, contracts.TenantID(tenantID))
	gate := make([]string, len(docs))
	for i, d := range docs {
		gate[i] = d.Hold
	}
	if ql, ok := any(a.Store).(quarantineLoader); ok && !a.DocsOnly {
		if rep.NewQuarantine, err = ql.LoadWithQuarantine(tctx, pgstore.LoadInfo{LoadID: rep.LoadID, DataVersion: before}, directory, res.Facts(), docs, recs); err != nil {
			return rep, err
		}
	} else {
		if rep.NewQuarantine, err = a.Store.SaveQuarantine(tctx, rep.LoadID, recs); err != nil {
			return rep, err
		}
		if err := a.loadInto(tctx, pgstore.LoadInfo{LoadID: rep.LoadID, DataVersion: before}, directory, res.Facts(), docs); err != nil {
			return rep, err
		}
	}

	for i, d := range docs {
		switch at := fmt.Sprintf("%s@v%d: ", d.ID, d.Version); {
		case d.Hold != "":
			rep.Holds = append(rep.Holds, at+d.Hold)
		case gate[i] != "":
			rep.KeptPublished = append(rep.KeptPublished, at+gate[i])
		}
	}
	if rep.Held = len(rep.Holds); rep.Held > 0 {
		a.Log.Warn("cổng chất lượng giữ lại tài liệu: các bản này KHÔNG được công bố", "tenant", tenantID, "load_id", rep.LoadID,
			"held", rep.Held, "holds", strings.Join(rep.Holds, " | "))
	}
	if len(rep.KeptPublished) > 0 {
		a.Log.Warn("cổng chất lượng không đạt nhưng kho đang công bố đúng nội dung này: giữ nguyên công bố", "tenant", tenantID,
			"load_id", rep.LoadID, "kept_published", strings.Join(rep.KeptPublished, " | "))
	}
	if rep.Vectors, err = a.Embed(ctx); err != nil {
		return rep, err
	}
	a.SetAsk(before)
	rep.ElapsedMs = time.Since(t0).Milliseconds()
	return rep, nil
}
