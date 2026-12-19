---
name: project-audit-mentor
description: >-
  Structured, step-by-step project audit and architecture mentoring workflow
  combining SOLID/Strategy DI with Lauren Tan's "All Code Is Slop (Except Mine)"
  environment-engineering playbook. Use when auditing a codebase, understanding
  system logic phase-by-phase and step-by-step, hunting slop/junk code/anti-patterns,
  turning prose rules into deterministic gates, or refactoring cleanly without band-aid patches.
---

# Project Audit Mentor — Step-by-Step Logic, Slop Hunting & Deterministic Gates

Use this workflow whenever auditing a codebase with the user so they deeply understand the business logic **first**, while systematically detecting **slop/junk code** and replacing fragile prose rules with **deterministic enforcement**.

## Core Mindset: "Slop Is an Environment Problem" (Lauren Tan — `@poteto`)

- **Codebase is the Prompt (`deepcoding`):** Agents ruthlessly copy whatever patterns exist in the repo. Frontload clean, high-signal context before coding (isolate broad search in subagents so legacy slop never pollutes context).
- **Engineer as Gardener:** Curate the environment so bad code is **structurally impossible or automatically rejected** (types, linters, AST gates), instead of lecturing agents with ever-growing markdown rules. Only codify rules from observed recurring failure modes.
- **Verification Is the Long Pole ("Review Proof, Not Code"):** Tests alone are not sufficient — code is verified only when actually run and proven with concrete artifacts (failing→passing test, runtime output/trace, or UI screenshot). Never scale parallel agents until verification is airtight.
- **Do the First Unit by Hand, Then Build the Lever:** For migrations/refactors, do 1 leaf unit by hand first to establish what "good" looks like, then build deterministic scripts/codemods + checkers and ship small verified slices.

## Iron Rules

1. **Strict Separation: Product Flows vs. Engineering Discipline (Tách Bạch Sản Phẩm vs. Quy Trình Build Code)**
   - **Product Roadmap & Audit Phases** describe ONLY what **end-users, tenant admins, and enterprise systems experience and use** (e.g., Onboarding a company, Logging in via Enterprise SSO, Uploading & cleaning documents, Asking questions with verified answers, Running controlled actions, Auditing results).
   - **NEVER put developer/AI workflow rules** (pre-commit hooks, line-count ceilings, comment cleanup, naming lint, CI scripts) as "Phase 0" of the Product Roadmap. Those belong strictly in **Engineering Harness / Dev Rules** (`.agents/rules/` and `.agents/skills/repo-quality-gate/`).
   - Write all Product Roadmap and Phase/Step explanations in **plain human business language** (who acts, what happens step-by-step, what outcome they get) — keep code paths/file lists as a compact technical appendix, never mixing code jargon into the business narrative.

2. **Cohesive Flow Rule for Splitting Steps (Luật Chia Step — Không Xé Lẻ Cơ Học)**
   - **Only split into separate Steps when two flows can be triggered or used independently** by a user or system event.
   - Logic blocks that **always execute together as a tightly coupled chain** inside one user action (e.g., *Verify SSO JWT → Lookup DB membership → Compute RBAC capabilities → Return `/v1/auth/me`*) MUST be modeled as **ONE single Step with internal sub-stages**, NOT fragmented into 4 artificial steps.
   - Shared utility libraries (exact math `*big.Rat`, text normalization, base DTO contracts) are **Shared Foundations / Helpers**, NOT standalone product steps.

3. **Thin Composition Root & Pre-Edit Placement Gate (Chống Nhồi `app.go` / `cmd/` Thành God-Package)**
   - **Bắt buộc tự hỏi 3 câu trước khi gõ 1 dòng code vào bất kỳ tệp nào:**
     1. *Tệp này sinh ra để làm đúng 1 việc gì (SRP)?* (`cmd/eais/{main.go,serve.go,app.go}` chỉ là **Composition Root / Bộ nối DI** — khởi tạo, nối dependency, gọi chạy; **TUYỆT ĐỐI CẤM** viết logic nghiệp vụ, state machine, thuật toán, formatter, hay kho lưu trữ bên trong `cmd/`.)
     2. *Logic mới này thuộc tầng chuẩn nào trong kiến trúc 7 tầng?*
        - Quy tắc nghiệp vụ / State machine (vd: HITL Approvals, Commands) → `execution/<domain>/`
        - Định tuyến đa tenant / Pack / Auth / Policy → `core/<domain>/`
        - Giám sát / Chuỗi kiểm toán / Prometheus format → `observability/traces/`
        - Hạ tầng lưu trữ / Rate limit / HTTP Security Middleware → `platform/<infra>/`
        - Kiểm thử hồi quy / Release Gate → `evals/rag/`
        - `cmd/eais/` chỉ giữ **thin adapter** (giải mã HTTP/CLI → gọi đúng 1 hàm của tầng chuyên trách → trả kết quả).
     3. *Mình nên tự code trực tiếp vào tệp đang mở hay tách ra package chuyên trách theo Design Pattern chuẩn rồi chỉ inject & gọi?*
        - Dùng **Hexagonal (Ports & Adapters)** + **Repository Pattern** + **Strategy Registry** + **Composition Root DI**. Nếu thấy bản thân chuẩn bị sửa `app.go` hoặc `server.go` để nhét thêm struct/logic → **DỪNG NGAY**, đặt logic vào đúng tầng của nó trước!

4. **Ground Truth First, "In Your Own Words" & Code-First Design (No Distortion, No Abstract Plan Mode)**
   - Before naming phases or describing what a project does, read authoritative architecture docs, entrypoints, and architecture/contract tests. Never oversimplify a multi-pillar system.
   - **Indirect Prompting ("In Your Own Words") & Goal vs. Process:** For ambiguous tasks or messy bug reports, restate the root problem and end business **Goal** in plain language before coding (separating goal from legacy process steps).
   - **Code-First Prototyping:** Plan with real **types, interfaces, and call-site signatures** (not long abstract plans that hallucinate theoretical risks). Scrap a design immediately if implementation forces repeated workarounds or unsafe casts.

5. **Phase Roadmap + Materialized Feature Map Upfront**
   - Break the project into clear, ordered **Phases** in a roadmap artifact.
   - For each Phase/Step, maintain a concise **Feature Map** ("materialized memory" to save tokens): exact file/module paths, user-POV flow, gotchas, and **1 single CLI verification command** (e.g., `go test -count=1 ./core/contracts/...`).
   - Before entering any Phase, list all its **Step Items** (`Step X.1 → Step X.N`).

6. **Strict Whole-Step Holistic Gate (BA & System Architect First in Chat, Findings in Report)**
   - Audit **exactly ONE complete Step (`Step X.Y`)** per turn — do NOT fragment a Step into tiny micro-substeps (`X.Y.1`, `X.Y.2`...) that break end-to-end context. Read all files belonging to the Step, clean/refactor the whole Step holistically to production quality, and present the complete connected flow of that Step.
   - **In chat (Góc nhìn BA & System Architect thực chiến — Human-First, Non-Go-Native):**
     - Người dùng có tư duy lập trình, kiến trúc hệ thống và biết debug, nhưng **không chuyên Go** và **không phải người viết code ban đầu**.
     - **Văn nói đời thường trước, code sau:** Luôn kể luồng nghiệp vụ thành một câu chuyện xuyên suốt từ lúc sự kiện xảy ra → đi qua từng trạm kiểm soát nào → biến đổi dữ liệu ra sao → quyết định cuối cùng là gì. Bắt buộc dùng **ví dụ dữ liệu thực tế** (ví dụ: nhân viên Nguyễn Văn A thuộc `PRJ-A`, câu hỏi thực tế của khách hàng, con số thật).
     - **Dịch thuật ngữ Go sang tư duy phổ thông:** Khi nhắc tới thuật ngữ đặc thù Go (`struct`, `interface`, `*big.Rat`, `context.Context`, `map`, slice, goroutine/immutability...), luôn mở ngoặc giải thích ngắn gọn bằng khái niệm chung (ví dụ: `context.Context` *(chiếc phong bì mang theo suốt 1 lượt gọi)*, `interface` *(bản hợp đồng đầu vào/đầu ra)*, `immutable runtime` *(bộ nhớ chỉ đọc dùng chung an toàn cho nhiều luồng)*, `*big.Rat` *(số phân số chính xác tuyệt đối, không bị lệch như số thực)*).
     - **Bản đồ đọc code & Cắm chốt Debug cho người học lại từ đầu:** Ở cuối mỗi Step, luôn chỉ rõ:
       1. *Thứ tự 2–3 tệp nên mở đọc trước* (kèm link `file://` và lý do mở tệp đó để hiểu đúng phần gì).
       2. *1–2 điểm cắm Breakpoint cụ thể* (`*_test.go:dòng`) cùng **1 lệnh CLI chạy test/debug** để người dùng tự bấm chạy, soi biến (`Variables`) và kiểm chứng luồng bằng tay.
   - **In the Findings Report artifact** (`<project>_audit_findings_report.md`): Record every finding under **4 explicit buckets** so nothing is forgotten, without cluttering the logic walkthrough unless asked:
     1. **Đã tốt (Keep):** Strong deterministic invariants worth preserving.
     2. **Logic / Architecture Issues:** Bugs, tight coupling, leaky boundaries, missing contracts.
     3. **Slop, Quality, SOLID & Performance Radar (Định nghĩa rõ các nhóm "Rác / Chưa chuẩn" để sửa sạch 1 lần):**
        - **Slop / Junk Code (Code rác — BẮT BUỘC XÓA):**
          1. *Comment rác (99% comment):* Comment lặp lại tên hàm/trường, comment giải thích dài dòng, comment lịch sử sửa lỗi (`F-031`, `R2-03`, `soát độc lập...`), comment chữa cháy (`// đừng xóa`, `// hack`, `// tạm thời`). Chỉ giữ chỉ thị biên dịch (`//go:build`, `//go:embed`). Mọi ràng buộc phải ép vào **tên hàm, type, lint, hoặc test**.
          2. *Code chết & dư thừa:* Dead code, hàm bọc 1 dòng vô nghĩa, type alias tương thích ngược cũ (`type Policy = policy.Policy`), biến/tham số không dùng, tệp `.md` lỗi thời.
          3. *Đặt tên hỗn tạp / tiếng Việt trong mã nguồn:* **Cấm đặt tên tệp `.go`, struct, hàm, biến bằng tiếng Việt không dấu** (`hoi_vi.go`, `kieu_cha_test.go`, `bochay_test.go`, `duocDoc`, `cham`...). Toàn bộ tên tệp & định danh kỹ thuật phải dùng **tiếng Anh chuẩn, tự giải nghĩa**; chỉ giữ tiếng Việt cho chuỗi hiển thị người dùng/lỗi nghiệp vụ hoặc dữ liệu pack YAML của tenant tiếng Việt.
        - **Code chưa đẹp / Thiếu tường minh (Implicit & Ugly):** Silent defaults/fallbacks, god files (>400 lines mixing multiple responsibilities), overly clever indirection, magic strings/numbers.
        - **SOLID & Design Pattern Violations (Code chưa chuẩn kiến trúc):** SRP violations, OCP violations (hardcoded `switch`/`if` chains instead of Strategy/Registry DI), DIP violations (concrete infra coupling instead of interfaces), mutable global state.
        - **Big-O, Systems & Performance Smells (5 Nguyên Lý Hệ Thống):**
          1. *Shift Work in Time:* Avoidable `O(n²)` / `O(n×m)` nested loops, regex/replacer/index rebuilding inside hot paths (push to init/load/write time via precompiled `map`/index `O(1)`).
          2. *Reduce Cardinality Early (Multi-Stage Funnel):* Calling expensive retrieval/LLM before cheap deterministic gates, policy checks, or exact truth lookups.
          3. *Hardware Sympathy:* Deep `OFFSET/LIMIT` pagination (use Keyset `(created_at, id)`), full-blob RAM reads on large uploads/exports (use Streaming), excessive hot-path allocations (pre-allocate slices; use `sync.Pool` only with strict reset).
          4. *Batching & Coalescing:* N+1 DB/embedding queries (batch with `IN (...)` / bulk upsert), hot-key cache stampede (coalesce with `singleflight`).
          5. *Exactness Boundary:* Never use approximate math on financial/truth values (`*big.Rat` required); reserve approximate/compressed structures (HNSW, RRF, Bloom) strictly for retrieval/early-reject.
        - **Dev/Prod Feature Divergence (Phân biệt tính năng Dev vs Prod):** Any code path or comment that splits feature behavior between "dev" and "prod". All feature code must run ONE single production-grade path; environment differences belong **strictly in ENV/config** (DSNs, secrets, issuers, TTLs, log verbosity / external request logging).
     4. **Inverse Pyramid of Corrections (Prose → Gate):** Whenever a rule currently lives only in prose (`AGENTS.md`, `CLAUDE.md`, comments) or is easy to violate, propose pushing it UP the pyramid:
        - **Tier 1 — Deterministic Design & API Boundaries:** Make invalid states/imports impossible by construction (types, private constructors, package boundaries).
        - **Tier 2 — Static Checks, Custom Linters & Architecture Tests:** Turn repeated review feedback into failing lint/arch tests with **actionable error messages** telling the agent *how* to fix the root cause (then delete the redundant prose rule!).
        - **Tier 3 — Runtime / Property / Formal Verification:** CLI checks, property-based tests, mutation tests, or fresh-agent review producing concrete **Verification Artifacts**.
        - **Tier 4 — Thin Prose (Last Resort):** Keep markdown instructions minimal, strictly for judgment-dependent guidance.
   - **STOP AND WAIT:** Never advance to the next Step or Phase until the user finishes asking questions and explicitly confirms moving on.

7. **Explicitness & Simplicity Over Cleverness (Code Tường Minh — Không Phức Tạp Hóa)**
   - **Explicit over Implicit:** Make execution modes, states, and failure paths explicit via typed enums/structs (e.g., `ExecutionMode`: `human_direct` | `delegated_agent` | `service_direct`) rather than guessing from scattered boolean checks or silent fallbacks.
   - **Single Source of Truth for Validation:** Never duplicate validation rules with slightly different logic in two places; centralize invariants in one explicit method.
   - **Flat, Readable Flow:** Prefer direct, linear code over nested indirection or 1-line pass-through wrappers. Every abstraction must earn its keep.
   - **Dev/Prod Parity (One Production Code Path):** Write all feature logic to production standard from day one. Never fork feature behavior by environment ("dev does X, prod does Y"). Only runtime parameters (secrets, endpoints, DSNs, TTLs, external request logging) vary via ENV/config.

8. **Zero Band-Aid Patches — Anti-Cosmetic Refactoring Gate (Chống Refactor Mỹ Phẩm Bề Mặt)**
   - **Định nghĩa "Refactor Thất Bại (Cosmetic-Only Failure)":** Chỉ xóa comment, format lại code, đổi tên tệp, hoặc cắt cơ học 1 tệp 600 dòng thành 2 tệp 300 dòng trong cùng package mà **không thay đổi logic, cấu trúc dữ liệu, Big-O hay giao tiếp interface** thì bị tính là **THẤT BẠI (Incomplete Audit)**.
   - **4 Nâng cấp Thực chất Bắt Buộc (kèm bằng chứng `Before → After` khi báo cáo tối ưu 1 package/Phase):**
     1. **Thuật toán & Cấu trúc dữ liệu (Big-O):** Chỉ rõ vòng lặp lồng nhau `O(n²)`/`O(n×m)`, cấp phát bộ nhớ thừa, hoặc tính toán lặp trong hot-path → thay bằng `map`/index biên dịch sẵn `O(1)`, pre-allocation, hoặc single-pass scan.
     2. **Kiến trúc & Design Pattern (SOLID):** Chuyển các chuỗi `switch`/`if-else` phình to thành **Strategy Pattern / Registry / Interface** (OCP & DIP); tách rõ ranh giới phụ thuộc (không để tầng nghiệp vụ gọi thẳng infra/SQL/HTTP cụ thể); giữ duy nhất 1 luồng code chuẩn production (zero dev/prod feature divergence).
     3. **Thiết kế Kiểu Dữ Liệu Chống Sai (Illegal States Unrepresentable):** Thay thế primitive obsession (chuỗi `string` trôi nổi, cờ `bool` chồng chéo, struct rỗng thiếu validate) bằng **typed enum, private constructor, hoặc immutable struct** sao cho trạng thái sai không thể biên dịch hoặc bị chặn ngay lúc khởi tạo.
     4. **Zero Slop & Zero Định danh Tiếng Việt ở Bất Kỳ Đâu (Kể cả Tên Hàm Test):** Xóa 100% comment rác/lịch sử/mã lỗi (`F-031`, `R2-03`...)/chữa cháy, dead code, wrapper 1 dòng, legacy type alias; đổi toàn bộ tên tệp `.go`, struct, hàm, biến **và cả tên hàm test** (ví dụ `TestDanhTinh...`, `TestKhongTenHang...`) sang tiếng Anh chuẩn tự giải nghĩa.
   - **Push Rules Up the Inverse Pyramid:** Convert prose rules into compile-time types/constructors, static checks/architecture tests (with actionable error messages explaining how to fix the root cause), and runtime behavior tests.

9. **Stop-the-Line Bugfix, Runtime Verification Proof & Core Codeowners**
   - **Stop-the-Line (`Triage → Repro → Minimal Provable Fix`):** Reproduce bugs with concrete evidence (hit flaky/runtime state twice) before editing. Any stage can stop the line if behavior is by-design, non-reproducible, or too risky.
   - **Review Proof, Not Code:** Unit tests alone are not sufficient for behavioral changes — present **Verification Artifacts** (failing → passing test output, `go vet` / `gatecheck` output, actual runtime API/CLI trace or UI screenshot).
   - **Agentic Codeowners:** Any change touching `core/policy/`, `core/contracts/`, `core/auth/`, `platform/httpsec/`, `platform/keyvault/`, `platform/pgstore/`, `db/migrations/`, `.repo-gates.json`, or root `*_gate_test.go` requires explicit human approval before merging.
   - Never commit or push without explicit user instruction; always check target remote (`origin` vs locked `upstream`) and scan staged diffs for secrets.

## Standard Turn Format (During a Step Audit)

1. **Step Title & Feature Map** (1-line business goal + exact files + 1 CLI verification command).
2. **BA & System Architect Story Walkthrough** (plain-language end-to-end flow with concrete real-world examples like user Nguyễn Văn A / `PRJ-A`, and inline translations of Go terms into universal concepts).
3. **Code Reading Map & Debug Checkpoints** (ordered 2–3 files to open first + why; 1–2 concrete Breakpoint lines in `*_test.go` + 1 CLI command to run/debug and inspect `Variables`).
4. **Findings Logged Note** (confirm Good / Logic / Slop / SOLID / Big-O / Deterministic Gate items were appended to `<project>_audit_findings_report.md`).
5. **Gate Prompt** (pause and wait for user questions, debug observations, or approval to refactor / proceed to the next Step).

## Repo Topology, Cohesion & Deletion Gate (Major Refactor Playbook)

1. **Canonical 7-Layer Folder Topology (100% English Paths):**
   - Every directory and filename across the entire repository (`core/`, `data/`, `intelligence/`, `reliability/`, `execution/`, `platform/`, `observability/`, `cmd/`, `evals/`, `scripts/`, `tenants/`) must use **clean English names** — zero Vietnamese-without-diacritics paths (`dot-bien`, `cong`, `kiemcongcu`, `kho.go`, `ngu_canh.go`, `tep.go`, `tung_cau.go`, `kiemca`).
   - Layers: `core/` (immutable kernel & orchestrator) · `data/` (ingestion/normalization/entity/truth) · `intelligence/` (intent/router/rag/models) · `reliability/` (S9 validation) · `execution/` (commands/reports) · `platform/` + `db/migrations/` (PostgreSQL RLS) · `observability/` (traces/sanitize) · `cmd/` (CLI/HTTP & external adapters).

2. **Cohesion & SRP Rules (What to Consolidate vs What to Split):**
   - **Consolidate (DRY):** Centralize duplicated utilities (`meta.DecodeStrict`, `normalization.Fold`, `decimal`, redaction helpers), registries (`RouteHandler`, `ValueValidator`), and scattered historical mutation scripts into one unified catalog/runner.
   - **Split (SRP):** Any production file >350–400 lines mixing ≥2 distinct responsibilities must be decomposed into cohesive domain modules (e.g., `rag`: `visibility.go` + `scoring.go` + `expansion.go`; `ingress`: `burst.go` + `dedup.go` + `speaker.go`; `commands`: `pipeline.go` + `idempotency.go` + `executor.go`).

3. **Deletion & Cleanup Gate (Unwired vs Dead Code Guard):**
   - **NEVER equate `0 external callers` with `dead/junk code`:** Before proposing deletion of ANY file/function, ALWAYS run a 3-point check:
     1. *Intra-package callers:* Check whether another file in the SAME package calls it (e.g., `vision_preflight.go` → `AssessImageQuality`).
     2. *Adjacent infrastructure/routes/tables:* Check whether HTTP routes, PG tables/stores, or UI tabs already exist waiting to wire it (e.g., `handlers_workflows.go` + `eais_workflow_runs`).
     3. *Explicit 3-way classification:* Label every file honestly as **Live**, **Unwired Building Block** (tested value not yet wired — KEEP or wire, do not call "junk"), or **Duplicate/Obsolete** (extract unique value first, then delete).
   - Remove huge binary/SQL dumps (`.dump`, `.sql.gz`) from Git tracking and block them in `.gitignore`.
   - Keep only essential markdowns (`README.md`, `repo_structure_blueprint.md`, mandatory test fixtures, and 1 audit report).
   - Standardize all `*_test.go` test function names to descriptive English and enforce via automated architecture gates.

4. **Clean Version Upgrade Workflow (5 Closed Waves):**
   - Read `repo_structure_blueprint.md` → (1) Prune dumps/bloat/scripts → (2) Canonical English topology → (3) DRY consolidation + SRP/Big-O/SOLID rewrites → (4) English test names + stricter gates → (5) Regenerate `repo_structure_blueprint.md` + verify `go vet ./...` & `go test -count=1 ./...` 100% green.

5. **Anti-Slop Structural Gates (Bắt buộc enforce bằng test/lint cho mọi dự án):**
   - **No Test-File Explosion:** Nghiêm cấm tạo file `*_test.go` mới cho từng bug fix, sprint, hoặc mã ticket (`u3b_test.go`, `a25_test.go`, `round2_test.go`, file `< 50` dòng). Mọi regression case bắt buộc gộp vào `<feature>_test.go` tương ứng bằng **table-driven tests**.
   - **No Binaries Inside Data Directories:** Thư mục dữ liệu/fixtures (`tenants/`, `examples/`, `docs/`) TUYỆT ĐỐI không chứa `package main` / CLI tool. Mọi công cụ benchmark/generator phải đặt tập trung tại `tools/` hoặc `cmd/`.
   - **Clean Root & English Scripts:** Root repository chỉ giữ `README.md`, file build/config gốc (`go.mod`, `Dockerfile`, `.gitignore`) và root gate tests; toàn bộ tài liệu thiết kế/audit/roadmap nằm trong `docs/`. Toàn bộ `scripts/` phân loại theo `scripts/{dev,ci,eval}/` với tên 100% tiếng Anh, cấm lưu file `.txt` chứa commit hash hay log tạm trong Git.
   - **Immutable History Guard:** Không bao giờ đổi tên các file SQL migration đã chạy production (gây vỡ checksum); chỉ khóa quy chuẩn đặt tên từ số migration kế tiếp trở đi.
