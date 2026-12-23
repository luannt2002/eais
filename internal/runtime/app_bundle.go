package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/internal/packloader"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

func NewAppFromBundle(cfg Config, bundle overlay.ConfigBundle, label string, st Store, log *slog.Logger) (*App, error) {
	if len(bundle.PackFiles) == 0 {
		return nil, fmt.Errorf("pack bundle %s: thiếu pack_files trong eais_config_versions", label)
	}
	fsys := packloader.NewMemoryPackFS(bundle.PackFiles)
	return newAppFromFS(cfg, fsys, &bundle, label, st, log)
}

func applyBundleOverrides(rt *packloader.Runtime, bundle *overlay.ConfigBundle) {
	if rt == nil || bundle == nil {
		return
	}
	m := &rt.Meta
	if instr := strings.TrimSpace(bundle.Instructions); instr != "" {
		if m.Prompt == nil {
			m.Prompt = &meta.AnswerPrompt{Version: "db-overlay", EffectiveFrom: "live"}
		}
		m.Prompt.Role = instr
	}
	if bundle.Temperature != nil {
		v := *bundle.Temperature
		m.Temperature = &v
	}
	if bundle.MaxTokens > 0 {
		m.MaxTokens = bundle.MaxTokens
	}
	if bundle.AnswerModel != nil {
		m.AnswerModel = *bundle.AnswerModel
		if m.AnswerModel && rt.Templates != nil && strings.TrimSpace(rt.Templates["knowledge_answer_model"]) == "" {
			rt.Templates["knowledge_answer_model"] = "Theo {title}: {procedure}"
		}
	}
	if dlp := strings.TrimSpace(bundle.DLPProfile); dlp != "" {
		m.DLPProfile = dlp
	}
	if bundle.KnowledgeFallbackMinCover != nil {
		v := *bundle.KnowledgeFallbackMinCover
		rt.KnowledgeMinCover = &v
	}
	if bundle.Capabilities != nil {
		c := bundle.Capabilities.Normalized()
		m.Capabilities = &meta.BotCapabilitiesConfig{
			Input:  meta.InputCapabilitiesConfig{Text: c.Input.Text, Image: c.Input.Image, File: c.Input.File, Audio: c.Input.Audio},
			Output: meta.OutputCapabilitiesConfig{Text: c.Output.Text, Image: c.Output.Image, File: c.Output.File, Video: c.Output.Video},
		}
	}
	if rt.Templates != nil && bundle.Extra != nil {
		if rawTmpl, ok := bundle.Extra["refusal_templates"].(map[string]any); ok {
			allowed := []string{"out_of_scope", "no_knowledge", "fallback_unverified", "forbidden", "clarify_missing"}
			for _, k := range allowed {
				if val, ok := rawTmpl[k].(string); ok && strings.TrimSpace(val) != "" {
					rt.Templates[k] = strings.TrimSpace(val)
				}
			}
		}
	}
}

func newAppFromFS(cfg Config, fsys fs.FS, bundle *overlay.ConfigBundle, label string, st Store, log *slog.Logger) (*App, error) {
	rt, err := packloader.LoadFS(fsys, label)
	if err != nil {
		return nil, err
	}
	applyBundleOverrides(rt, bundle)
	if !ValidTenantID(rt.Meta.Tenant) {
		return nil, fmt.Errorf("pack %s: tenant %q không hợp lệ (chữ thường, số, gạch ngang / dưới)", label, rt.Meta.Tenant)
	}
	var sm ingestion.SourceMap
	var docsOnly bool
	sourceName := "sources.yaml"
	rawSources, rerr := fs.ReadFile(fsys, sourceName)
	if errors.Is(rerr, fs.ErrNotExist) {
		sourceName = "sources.json"
		rawSources, rerr = fs.ReadFile(fsys, sourceName)
	}
	if errors.Is(rerr, fs.ErrNotExist) {
		docsOnly = true
		if len(rt.Metrics.MetricIDs()) > 0 {
			return nil, fmt.Errorf("pack %s khai chỉ số nhưng thiếu sources.yaml/sources.json: %w", label, rerr)
		}
		log.Info("pack chỉ tài liệu (không có sources): chỉ nạp docs/", "pack", label)
	} else if rerr != nil {
		return nil, rerr
	} else {
		sm, err = ingestion.LoadSourcesBytes(filepath.Join(label, sourceName), rawSources, rt)
		if err != nil {
			return nil, err
		}
		if len(rt.Metrics.MetricIDs()) == 0 {
			docsOnly = true
		}
	}
	if bundle != nil && bundle.Extra != nil {
		if mode, ok := bundle.Extra["bot_mode"].(string); ok && strings.EqualFold(strings.TrimSpace(mode), "docs_only") {
			docsOnly = true
		}
	}

	cfgHash := rt.PackVersion
	var ragOverrides map[string]any
	if bundle != nil {
		cfgHash = bundle.Hash()
		ragOverrides = bundle.Extra
	}
	a := &App{RT: rt, ConfigHash: cfgHash, RAGOverrides: ragOverrides, sm: sm, DocsOnly: docsOnly, Store: st, DataRoot: cfg.Data, Model: &MeteredModel{Inner: &models.Extractive{}, Name: "extractive"}, Log: log}
	if err := a.configureRewriter(label); err != nil {
		return nil, err
	}
	if err := a.configureVision(label); err != nil {
		return nil, err
	}
	if err := a.configureAudio(label); err != nil {
		return nil, err
	}
	if err := a.configureAnswerAndKnowledge(cfg, label); err != nil {
		return nil, err
	}
	if a.Clock, err = parseClock(cfg, rt); err != nil {
		return nil, err
	}
	if err := a.loadCommandsFS(fsys, label); err != nil {
		return nil, err
	}
	dv := DataVersionNone
	if strings.TrimSpace(a.DataRoot) != "" {
		dv, err = DataVersion(a.TenantDir())
		if err != nil {
			return nil, err
		}
	}
	if l := ledgerOf(st); l != nil {
		lctx, lcancel := context.WithTimeout(contracts.WithTenant(context.Background(), contracts.TenantID(a.TenantID())), 5*time.Second)
		if rec, lerr := l.LatestLoad(lctx); lerr == nil && rec.DataVersion != "" {
			dv = rec.DataVersion
		}
		lcancel()
	}
	a.SetAsk(dv)
	return a, nil
}

func (a *App) configureAnswerAndKnowledge(cfg Config, label string) error {
	if ConfigureDevWireTap() {
		a.Log.Warn("BẬT Dev-Only External Egress Wire-Tap (EAIS_ENV=dev + EAIS_DEV_WIRETAP=true)")
	}
	switch answer := os.Getenv("EAIS_ANSWER_PROVIDER") != ""; {
	case !cfg.Answer:
	case answer != a.RT.Meta.AnswerModel:
		a.Log.Warn("model sinh câu S8 TẮT: cần cả pack bật answer_model lẫn EAIS_ANSWER_PROVIDER", "pack", label, "answer_model", a.RT.Meta.AnswerModel,
			"EAIS_ANSWER_PROVIDER", answer)
	case answer:
		g, err := models.NewAnswerer(models.ServiceFromEnv("ANSWER"))
		if err != nil {
			return fmt.Errorf("cấu hình model sinh câu (EAIS_ANSWER_*): %w", err)
		}
		bctx, bcancel := context.WithTimeout(context.Background(), 5*time.Second)
		if byokKey, ok, berr := ResolveTenantBYOKKey(bctx, a.Store, contracts.TenantID(a.TenantID()), os.Getenv("EAIS_ANSWER_PROVIDER"), os.Getenv); berr == nil && ok {
			g.SetAPIKey(byokKey)
			a.Log.Info("đã nạp khóa BYOK riêng của tenant cho model sinh câu S8", "tenant", a.TenantID())
		}
		bcancel()
		var gw models.Gateway = g
		if os.Getenv("EAIS_ANSWER_FALLBACK_PROVIDER") != "" {
			fb, fbErr := models.NewAnswerer(models.ServiceFromEnv("ANSWER_FALLBACK"))
			if fbErr != nil {
				return fmt.Errorf("cấu hình model dự phòng (EAIS_ANSWER_FALLBACK_*): %w", fbErr)
			}
			gw = BuildResilientAnswerer(
				models.ProviderBackend{Provider: g.Name(), Gateway: g},
				models.ProviderBackend{Provider: fb.Name(), Gateway: fb},
			)
		}
		if os.Getenv("EAIS_ANSWER_FAST_PROVIDER") != "" {
			fast, fastErr := models.NewAnswerer(models.ServiceFromEnv("ANSWER_FAST"))
			if fastErr != nil {
				return fmt.Errorf("cấu hình model nhánh nhanh (EAIS_ANSWER_FAST_*): %w", fastErr)
			}
			gw = &models.TieredGateway{Fast: fast, Strong: gw}
		}
		a.Model = &MeteredModel{Inner: AnswerFallback{Model: gw, Budget: AnswerBudget, Log: a.Log}, Name: g.Name()}
		a.Log.Warn("BẬT model sinh câu S8: câu hỏi + các đoạn bằng chứng người hỏi được đọc gửi ra dịch vụ ngoài")
	}
	if err := a.ConfigureKnowledge(); err != nil {
		return fmt.Errorf("cấu hình truy hồi tri thức (pack.yaml): %w", err)
	}
	switch embed := os.Getenv("EAIS_EMBED_PROVIDER") != ""; {
	case embed != a.RT.Meta.HybridRetrieval:
		a.Log.Warn("truy hồi lai TẮT: cần cả pack bật hybrid_retrieval lẫn EAIS_EMBED_PROVIDER", "pack", label, "hybrid_retrieval", a.RT.Meta.HybridRetrieval,
			"EAIS_EMBED_PROVIDER", embed)
	case embed:
		if err := a.EnableHybrid(); err != nil {
			return fmt.Errorf("cấu hình truy hồi lai (EAIS_EMBED_* / EAIS_RERANK_* / EAIS_RAG_*): %w", err)
		}
	}
	return nil
}

type documentUpserter interface {
	UpsertDocument(ctx context.Context, info pgstore.LoadInfo, doc rag.Document) error
}

type documentLoader interface {
	LoadDocuments(ctx context.Context, info pgstore.LoadInfo, docs []rag.Document) error
}

type uploadScopeKey struct{}

func WithUploadScopes(ctx context.Context, scopes ...string) context.Context {
	clean := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		if v := strings.TrimSpace(sc); v != "" {
			clean = append(clean, v)
		}
	}
	if len(clean) == 0 {
		return ctx
	}
	return context.WithValue(ctx, uploadScopeKey{}, clean)
}

func uploadScopesFrom(ctx context.Context) []string {
	v, _ := ctx.Value(uploadScopeKey{}).([]string)
	return v
}

func (a *App) IngestUploadedDocument(ctx context.Context, docStem, markdown string) (IngestReport, error) {
	t0 := time.Now()
	tid := a.TenantID()
	doc, err := rag.ParseMarkdownDocument(docStem+".md", markdown, tid)
	if err != nil {
		return IngestReport{}, contracts.Errorf(contracts.FaultInput, err.Error())
	}
	doc = (&rag.AutoContextualizer{}).Enrich(ctx, doc)
	if ws, ok := contracts.WorkspaceFrom(ctx); ok {
		if wsTag := strings.TrimSpace(string(ws)); wsTag != "" {
			tag := rag.WorkspaceScopePrefix + wsTag
			if !slices.Contains(doc.Scope, tag) {
				doc.Scope = append(doc.Scope, tag)
			}
		}
	}
	for _, tag := range uploadScopesFrom(ctx) {
		if !slices.Contains(doc.Scope, tag) {
			doc.Scope = append(doc.Scope, tag)
		}
	}
	if len(doc.ACL) == 0 {
		doc.ACL = a.RT.Policy.RoleNames()
	}
	sum := sha256.Sum256([]byte(tid + "\x00" + docStem + "\x00" + markdown))
	dv := hex.EncodeToString(sum[:])
	loadID := LoadIDOf(dv, a.RT.PackVersion, BuildRevision())
	info := pgstore.LoadInfo{LoadID: loadID, DataVersion: dv}
	tctx := contracts.WithTenant(ctx, contracts.TenantID(tid))
	if du, ok := any(a.Store).(documentUpserter); ok {
		if err := du.UpsertDocument(tctx, info, doc); err != nil {
			return IngestReport{}, err
		}
	} else if dl, ok := any(a.Store).(documentLoader); ok {
		if err := dl.LoadDocuments(tctx, info, []rag.Document{doc}); err != nil {
			return IngestReport{}, err
		}
	} else {
		if err := a.loadInto(tctx, info, nil, nil, []rag.Document{doc}); err != nil {
			return IngestReport{}, err
		}
	}
	a.SetAsk(dv)
	vec, err := a.Embed(ctx)
	if err != nil {
		return IngestReport{}, err
	}
	return IngestReport{
		LoadID:      loadID,
		DataVersion: dv,
		PackVersion: a.RT.PackVersion,
		Documents:   1,
		Vectors:     vec,
		ElapsedMs:   time.Since(t0).Milliseconds(),
	}, nil
}

func (a *App) loadCommandsFS(fsys fs.FS, label string) error {
	tools, err := discrepancy.LoadToolsFS(fsys, label, a.RT.Policy, a.RT.Metrics)
	if err != nil {
		return err
	}
	a.Tools = tools
	if len(tools.Names()) == 0 {
		a.Log.Warn("pack không có tool lệnh nào (tools.yaml vắng, đổi tên hay rỗng): không có route /v1/commands/<tool>", "pack", label)
	} else {
		a.Log.Info("đã nạp tool lệnh của pack", "pack", label, "tools", strings.Join(tools.Names(), ","))
	}
	ts := commandStoreOf(a.Store)
	if ts == nil {
		return nil
	}
	a.Cmds = map[string]*discrepancy.Pipeline{}
	for _, name := range tools.Names() {
		tool, _ := tools.Get(name)
		p, err := discrepancy.New(discrepancy.Deps{
			Tenant: a.TenantID(), Location: a.RT.Location, Tool: tool, Policy: a.RT.Policy, Catalog: a.RT.Metrics,
			Facts: a.Store, Directory: a.Store, Store: ts, PackVersion: a.RT.PackVersion, CodeVersion: BuildRevision(), Now: a.Now,
		})
		if err != nil {
			return fmt.Errorf("lệnh %s: %w", name, err)
		}
		a.Cmds[name] = p
	}
	return nil
}
