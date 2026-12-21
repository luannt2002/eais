# EAIS — Kiểm Kê Chi Tiết Thư Mục & Tệp Go (Đo Trực Tiếp Trên Đĩa)

> Tệp này được sinh tự động bằng script quét toàn bộ repo `luannt2002/eais` (không đoán số).

**Tổng quan:** `881` tệp `.go` (`472` prod / `409` test) · `158,865` dòng · `6,026` hàm (`func`) · `77` thư mục chứa mã Go · `0` tệp prod > 350 dòng.

## Mục lục thư mục

| Thư mục | Prod / Test | Dòng | Func | Max prod | Vai trò |
| :--- | :---: | :---: | :---: | :---: | :--- |
| `.agents/skills/eais-verify/scripts/` | 1 / 1 | 417 | 15 | 312 | — |
| `.agents/skills/repo-quality-gate/scripts/gatecheck/` | 2 / 1 | 787 | 23 | 350 | — |
| `cmd/eais/` | 2 / 0 | 20 | 2 | 11 | Entrypoint CLI/server siêu mỏng, ủy quyền thẳng vào `internal/cli` |
| `core/auth/` | 6 / 2 | 1,780 | 55 | 281 | Xác thực JWT/JWKS, OIDC multi-aud, revocation, delegation, RBAC |
| `core/brief/` | 2 / 2 | 652 | 42 | 292 | WorkingBrief state machine (GoFind sync): confirmed/inferred/stale, TTL, conflict, ordinal, PII guard |
| `core/contracts/` | 10 / 7 | 2,066 | 94 | 234 | Hợp đồng dữ liệu dùng chung (DTO, typed enums, Principal, Fault, Evidence, BotCapabilities) |
| `core/decimal/` | 1 / 2 | 292 | 20 | 132 | Số học phân số chính xác tuyệt đối `*big.Rat` (chống sai số float) |
| `core/normalizer/` | 2 / 1 | 455 | 22 | 233 | Chuẩn hóa tiền VN, khoảng số, ngày tương đối theo `Clock` +07:00 (GoFind sync, 0 regex) |
| `core/pipeline/` | 34 / 38 | 10,483 | 419 | 333 | Điều phối luồng hỏi đáp S0–S10, WorkingBrief hook, rolemask LLM boundary, pre-LLM guards |
| `core/pipeline/evidence/` | 3 / 1 | 361 | 13 | 152 | Tiện ích xử lý bằng chứng, mở rộng viết tắt và hậu kiểm bản nháp |
| `core/pipeline/ingress/` | 3 / 1 | 295 | 18 | 98 | Chuẩn hóa đầu vào kênh chat: BurstBuffer, MessageDeduper, speaker label |
| `core/pipeline/rewrite/` | 1 / 1 | 260 | 10 | 156 | Hợp đồng lịch sử hội thoại và viết lại câu hỏi |
| `core/planner/` | 1 / 1 | 425 | 16 | 295 | DAG code-first executor (GoFind sync): Executor `code` (0 token), budget, retry/fallback/replan |
| `core/policy/` | 3 / 3 | 1,222 | 44 | 327 | RBAC Default-Deny, quyền theo tenant và phạm vi bản ghi (`record_access`) |
| `core/proactive/` | 1 / 1 | 161 | 7 | 110 | 4 tầng rủi ro + 5 loại mơ hồ + ma trận Risk×Certainty (GoFind sync, tối đa 1 câu hỏi/lượt) |
| `core/qa/` | 1 / 2 | 214 | 11 | 54 | QA controls (header `X-EAIS-Now`, `X-EAIS-Task-ID`) và bộ fixture adversarial/injection |
| `core/telemetry/` | 2 / 2 | 401 | 22 | 202 | Nhật ký thực thi & token JSON theo schema GoFind, bắt buộc scrubber DLP |
| `core/tenant/` | 5 / 7 | 1,605 | 80 | 338 | Nạp pack tenant bất biến, registry có trần 1000 tenant, reload |
| `core/tenant/meta/` | 3 / 5 | 812 | 28 | 172 | Schema metadata của tenant pack và giải mã strict |
| `core/tenant/overlay/` | 3 / 4 | 882 | 31 | 278 | Overlay bản nháp cấu hình tenant + version store |
| `data/entityresolution/` | 1 / 1 | 562 | 23 | 323 | Nhận diện & giải nhập nhằng thực thể (có cache `CompiledIndex`) |
| `data/ingestion/` | 15 / 13 | 4,392 | 144 | 345 | Đọc/chuẩn hóa PDF, DOCX, XLSX, PPTX, TXT, attachment extractor, dedup, quarantine |
| `data/normalization/` | 16 / 15 | 5,778 | 227 | 284 | Chuẩn hóa Unicode, lexicon biên dịch sẵn, ngày/giờ, số chữ tiếng Việt |
| `data/sourceoftruth/` | 3 / 3 | 1,236 | 45 | 259 | Kho sự thật gốc, tính toán suy dẫn và truy vấn chính xác |
| `db/` | 1 / 0 | 6 | 0 | 6 | Embed thư mục SQL migrations (`db/migrations/`) |
| `evals/` | 7 / 7 | 2,650 | 112 | 270 | Bộ đánh giá hồi quy, thống kê G7 release gate, validate Win suite |
| `evals/baseline/` | 1 / 1 | 376 | 18 | 86 | So sánh kết quả với baseline cố định |
| `evals/mcnemar/` | 1 / 1 | 185 | 6 | 108 | Kiểm định thống kê McNemar giữa 2 phiên bản |
| `evals/rag/` | 5 / 14 | 4,846 | 147 | 322 | Metric RAG (faithfulness, precision@k, relevance) và semantic release gate |
| `evals/redteam/` | 3 / 1 | 229 | 12 | 105 | Kiểm thử đối kháng live (LLM adversarial) và pairwise judge |
| `execution/approvals/` | 3 / 1 | 387 | 15 | 115 | State machine duyệt 4 mắt HITL (người đề xuất ≠ người duyệt) |
| `execution/confirmtoken/` | 1 / 1 | 289 | 16 | 178 | One-time confirmation token HMAC gắn chặt bộ tham số (GoFind sync) |
| `execution/dataguard/` | 5 / 2 | 1,165 | 35 | 319 | Kiểm soát truy vấn và ghi đa engine (Postgres, MySQL, MongoDB) |
| `execution/dataguard/mongodb/` | 1 / 1 | 263 | 13 | 206 | Adapter validate/chạy MongoDB |
| `execution/dataguard/mysql/` | 1 / 1 | 203 | 10 | 146 | Adapter validate/chạy MySQL |
| `execution/dataguard/postgres/` | 1 / 1 | 163 | 9 | 99 | Adapter validate/chạy PostgreSQL |
| `execution/discrepancy/` | 9 / 13 | 8,585 | 397 | 316 | State machine xử lý phiếu lệch số C0–C7 |
| `execution/mcp/` | 3 / 2 | 730 | 23 | 260 | MCP JSON-RPC server/client kèm runtime `InputSchema` validation |
| `execution/quota/` | 2 / 1 | 390 | 15 | 146 | Đo lường quota, giới hạn tốc độ và gộp tin nhắn burst |
| `execution/reconcile/` | 15 / 11 | 6,212 | 341 | 260 | Đối soát số liệu tất định bằng `*big.Rat` |
| `execution/sqlguard/` | 19 / 9 | 5,152 | 172 | 330 | SQLGuard 4 lớp, templates an toàn, write preview, row-scope, cost ceiling |
| `execution/toolcalling/` | 2 / 2 | 457 | 18 | 167 | Điều phối gọi tool có kiểm soát |
| `execution/toolcalling/catalog/` | 1 / 1 | 185 | 9 | 149 | Danh mục tool sandboxed |
| `execution/workflow/` | 3 / 1 | 752 | 27 | 295 | Runner workflow có checkpoint (chưa nối luồng chính) |
| `intelligence/intent/` | 10 / 4 | 3,165 | 155 | 253 | Phân loại ý định tất định và trích xuất tham số |
| `intelligence/models/` | 21 / 18 | 6,279 | 215 | 324 | Cổng LLM vendor-agnostic: chat, SSE stream, tiered, failover, hedged, vision, audio, embed, prompt cache |
| `intelligence/rag/` | 17 / 23 | 7,885 | 268 | 345 | Facade RAG BiTemporal lai (BM25 + vector + RRF + CRAG) |
| `intelligence/rag/audit/` | 1 / 1 | 422 | 12 | 266 | Kiểm định chất lượng chunk và diff ingest |
| `intelligence/rag/chunk/` | 3 / 1 | 576 | 21 | 254 | Tách chunk và lưu trữ sự thật BiTemporal |
| `intelligence/rag/parse/` | 8 / 5 | 1,715 | 57 | 231 | Chuyển đổi PDF/DOCX/XLSX/PPTX/JSON/URL sang Markdown |
| `intelligence/rag/retrieve/` | 10 / 7 | 2,275 | 94 | 294 | RRF, rerank safety net, diversity, cliff filter, cache epoch |
| `intelligence/router/` | 2 / 2 | 915 | 31 | 297 | Định tuyến tới 8 `RouteKind` tất định |
| `internal/cli/` | 8 / 3 | 1,325 | 35 | 292 | Các lệnh CLI (`serve`, `ingest`, `sync-pack`, `migrate`, `trace`, `verify-release`) |
| `internal/gates/` | 0 / 5 | 1,158 | 37 | 0 | Cổng AST kiến trúc, chống comment slop, tên tiếng Anh, trần 350 dòng/file |
| `internal/httpapi/` | 54 / 60 | 20,930 | 650 | 350 | HTTP transport: single route table, middleware, upload streaming, brief, confirm, telemetry, SQL workflow |
| `internal/runtime/` | 15 / 12 | 3,244 | 134 | 332 | DI wiring `App`, optional features flags, BYOK decrypt, DB executor |
| `internal/testkit/` | 1 / 6 | 4,606 | 205 | 50 | Helper tải fixture cho test nội bộ |
| `internal/testkit/kb/` | 0 / 2 | 373 | 11 | 0 | Fixture tri thức mẫu |
| `internal/testkit/parity/` | 0 / 1 | 121 | 4 | 0 | Kiểm thử parity giữa các mode |
| `internal/testkit/sme/` | 0 / 1 | 92 | 4 | 0 | Fixture nghiệp vụ SME |
| `internal/testkit/win/gen/` | 7 / 1 | 1,900 | 70 | 272 | Bộ sinh dữ liệu benchmark Win |
| `internal/testkit/win/winrun/` | 3 / 4 | 1,302 | 39 | 294 | Trình chạy benchmark Win |
| `observability/metrics/` | 2 / 1 | 269 | 11 | 168 | Thống kê độ trễ P50/P95 theo tenant (bounded registry) & Prometheus |
| `observability/traces/` | 16 / 18 | 6,844 | 297 | 265 | Chuỗi kiểm toán SHA-256, deep redaction, block monitor, diagnostic hints, trace record |
| `platform/httpsec/` | 2 / 1 | 372 | 19 | 190 | Security headers, sliding rate limit, CORS |
| `platform/keyvault/` | 2 / 3 | 492 | 16 | 213 | Mã hóa BYOK AES-256-GCM multi-version KEK (`v1/v2`) |
| `platform/multidb/` | 2 / 1 | 367 | 21 | 135 | Tiện ích multi-DB |
| `platform/pgstore/` | 50 / 25 | 15,501 | 494 | 350 | Adapter PostgreSQL 17 `FORCE RLS` (brief, confirm token, approvals, vectors, audit, ingest jobs) |
| `platform/safenet/` | 5 / 2 | 673 | 28 | 118 | Chống SSRF lúc connect, private DB DSN guard, IP allowlist, two-tier limiter |
| `reliability/grader/` | 4 / 2 | 1,193 | 28 | 276 | Chấm điểm 5 bước pipeline |
| `reliability/guard/` | 7 / 5 | 1,184 | 49 | 302 | Two-Stage DLP (Luhn + entropy), prompt injection, prompt leak, tool output guard (kèm rolemask) |
| `reliability/rolemask/` | 1 / 1 | 198 | 15 | 116 | Che SĐT VN theo vai trong văn bản tự do (GoFind sync, 0 regexp, fuzz 26M execs) |
| `reliability/validation/` | 10 / 6 | 3,338 | 150 | 304 | Hậu kiểm S9: số học `*big.Rat`, cross-row check, typed claims |
| `scripts/gates/bodydiff/` | 1 / 1 | 366 | 18 | 246 | Tool so sánh diff body trong cổng kiểm |
| `simulations/fixtures/` | 1 / 0 | 144 | 4 | 144 | Loader fixture cho mô phỏng |
| `tools/sso-portal/` | 3 / 1 | 834 | 27 | 316 | Cổng SSO PKCE cục bộ phục vụ dev/demo |
| `ui/inspector/` | 1 / 1 | 24 | 1 | 9 | Asset UI inspector nhúng sẵn |

## Chi tiết từng tệp theo thư mục

### `.agents/skills/eais-verify/scripts/` — 1 prod / 1 test · 417 dòng · 15 func
*—*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `verify_diff.go` | prod | 312 | 12 | types: DiffReport |
| `verify_diff_test.go` | test | 105 | 3 | Test: TestIsCoreCodeownerPath, TestAnalyzeChangedFiles (+1 khác) |

### `.agents/skills/repo-quality-gate/scripts/gatecheck/` — 2 prod / 1 test · 787 dòng · 23 func
*—*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `arch_checks.go` | prod | 350 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `gatecheck_test.go` | test | 152 | 6 | Test: TestCheckGoFileCatchesAllRuleViolations, TestCheckGoFileCatchesForbiddenTestNames (+4 khác) |
| `main.go` | prod | 285 | 8 | types: SliceMapPair, RequiredStructField, Config |

### `cmd/eais/` — 2 prod / 0 test · 20 dòng · 2 func
*Entrypoint CLI/server siêu mỏng, ủy quyền thẳng vào `internal/cli`*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `main.go` | prod | 11 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `version.go` | prod | 9 | 1 | Nội bộ/khai báo hằng hoặc gói |

### `core/auth/` — 6 prod / 2 test · 1,780 dòng · 55 func
*Xác thực JWT/JWKS, OIDC multi-aud, revocation, delegation, RBAC*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `auth_test.go` | test | 640 | 14 | Test: TestJWKSVerifierRotationAndFailClosed, TestJWTAuthenticatorMemberSourceOfTruthAndTenantSuspended (+12 khác) |
| `authenticator.go` | prod | 79 | 5 | types: Authenticator, StaticAuthenticator, TokenRouterAuthenticator; fn: BearerToken, NewStaticAuthenticator, Authenticate |
| `claims.go` | prod | 102 | 4 | types: TokenClaims; fn: UnmarshalJSON, WithTenantHint, TenantHintFrom |
| `delegation.go` | prod | 259 | 9 | types: DelegationRecord, DelegationStore, AuditEvent; fn: IsActive, NewDelegationService, DelegateToAgent |
| `jwks.go` | prod | 275 | 8 | types: JWKSVerifier; fn: NewJWKSVerifier, Verify |
| `jwt.go` | prod | 281 | 11 | types: TokenVerifier, TokenCodec, MemberRecord; fn: NewHS256Signer, WithAudience, Sign |
| `multi_verifier.go` | prod | 38 | 2 | fn: NewMultiTokenVerifier, Verify |
| `multi_verifier_test.go` | test | 106 | 2 | Test: TestJWKSVerifierSupportsES256, TestMultiTokenVerifierSupportsMultipleSigners |

### `core/brief/` — 2 prod / 2 test · 652 dòng · 42 func
*WorkingBrief state machine (GoFind sync): confirmed/inferred/stale, TTL, conflict, ordinal, PII guard*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `brief.go` | prod | 292 | 18 | types: Slot, Conflict, Outcome; fn: New, Apply, ResolveConflict |
| `brief_test.go` | test | 102 | 6 | Test: TestTransitions, TestConflictNoSilentOverwrite (+4 khác) |
| `service.go` | prod | 142 | 9 | types: Observation, Service; fn: NewService, KeyOf, WithClock |
| `service_test.go` | test | 116 | 9 | Test: TestObserveExtractsAndPersistsAcrossTurns, TestObserveConflictAsksOnceThenAcceptsReassertion (+7 khác) |

### `core/contracts/` — 10 prod / 7 test · 2,066 dòng · 94 func
*Hợp đồng dữ liệu dùng chung (DTO, typed enums, Principal, Fault, Evidence, BotCapabilities)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `ask.go` | prod | 137 | 4 | types: Usage, Claim, Draft; fn: Valid, ParseClaimKind, Valid |
| `contracts_edge_cases_test.go` | test | 261 | 6 | Test: TestPrincipalValidateRejectsControlCharsAndPadding, TestNormalizeScopesAndActorCloneIsolation (+4 khác) |
| `entity.go` | prod | 36 | 1 | types: EntityRef, AmbiguousMention, Resolution; fn: OfType |
| `evidence.go` | prod | 119 | 4 | types: SourceRef, DocumentVersionInfo, KnowledgeNotice; fn: Valid, Error, Index |
| `fault.go` | prod | 125 | 11 | types: Fault; fn: ThirdParty, Infra, Error |
| `fault_ctx_test.go` | test | 67 | 2 | Test: TestFaultClassificationRetryAndHTTPStatus, TestTenantAndKnowledgeContext |
| `fault_test.go` | test | 82 | 4 | Test: TestLabelKeepsInnermostFault, TestLabelNilReturnsNil (+2 khác) |
| `media.go` | prod | 167 | 7 | types: InputCapabilities, OutputCapabilities, BotCapabilities; fn: Valid, Valid, DefaultBotCapabilities |
| `principal.go` | prod | 234 | 17 | types: Actor, Principal; fn: Valid, NormalizeScopes, Validate |
| `principal_test.go` | test | 111 | 4 | Test: TestPrincipalDualIdentityAndValidation, TestPrincipalValidateFailures (+2 khác) |
| `route.go` | prod | 199 | 10 | types: Slot, Intent, Step; fn: Valid, AllRoutes, ImplementedRoutes |
| `route_outcome_test.go` | test | 108 | 2 | Test: TestRoutePlanAndOutcomeValidation (+1 khác) |
| `tenantctx.go` | prod | 74 | 6 | types: KnowledgeQuery, RetrievalReport; fn: WithTenant, TenantFrom, WithWorkspace |
| `value.go` | prod | 180 | 8 | types: Value, Span, Ambiguity; fn: Valid, Validate, Validate |
| `value_test.go` | test | 77 | 2 | Test: TestValueAndSpanValidation, TestValueValidateRejectsNonDecimalNumbers |
| `why_text.go` | prod | 34 | 2 | fn: Quote, Brief |
| `why_text_test.go` | test | 55 | 4 | Test: TestQuoteDoesNotEscapeQuotes, TestQuoteWrapsAndPreservesSearchableText (+2 khác) |

### `core/decimal/` — 1 prod / 2 test · 292 dòng · 20 func
*Số học phân số chính xác tuyệt đối `*big.Rat` (chống sai số float)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `decimal.go` | prod | 132 | 16 | fn: Parse, FormatDisplay, Format |
| `decimal_fuzz_test.go` | test | 45 | 1 | Test: FuzzDecimalExactArithmeticProperties |
| `decimal_test.go` | test | 115 | 3 | Test: TestExactDecimalArithmetic, TestExactRatArithmeticAndFormatDisplay (+1 khác) |

### `core/normalizer/` — 2 prod / 1 test · 455 dòng · 22 func
*Chuẩn hóa tiền VN, khoảng số, ngày tương đối theo `Clock` +07:00 (GoFind sync, 0 regex)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `datetime_vn.go` | prod | 108 | 6 | types: Clock, SystemClock, FixedClock; fn: Now, Now, ResolveRelative |
| `money.go` | prod | 233 | 11 | types: MoneyResult; fn: ParseMoneyVND, ParseMoneyRange, ParseIntRange |
| `normalizer_test.go` | test | 114 | 5 | Test: TestParseMoneyVND, TestParseMoneyRange (+3 khác) |

### `core/pipeline/` — 34 prod / 38 test · 10,483 dòng · 419 func
*Điều phối luồng hỏi đáp S0–S10, WorkingBrief hook, rolemask LLM boundary, pre-LLM guards*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `abbreviation_test.go` | test | 62 | 3 | Test: TestExpandAbbr, TestAbbreviationRetrieval (+1 khác) |
| `answer_mode.go` | prod | 50 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `answer_mode_test.go` | test | 341 | 17 | Test: TestModeDefaultYNhuLegacy, TestModePerClaimTyped (+15 khác) |
| `answer_relevance_test.go` | test | 102 | 6 | Test: TestKnowledgeChunkWithoutDieuQuestionChange, TestKnowledgeChunkArrayFullPreserves (+4 khác) |
| `ask.go` | prod | 224 | 2 | types: KnowledgeRetriever, IntentFallback, StructuredQueryExecutor; fn: Handle |
| `ask_regression_r_test.go` | test | 129 | 5 | Test: TestSentenceStartDauChamLung, TestClaimConnector (+3 khác) |
| `ask_stages.go` | prod | 201 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `ask_test.go` | test | 57 | 4 | Test: TestFragmentValueContainsPlaceholderUnchanged, TestFragmentDoesNotMergeNumbersViaTemplateBoundary (+2 khác) |
| `attachment_evidence.go` | prod | 73 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `attachment_evidence_test.go` | test | 46 | 1 | Test: TestAttachmentEvidenceLabelsAndSkipsBlocked |
| `brief_hook.go` | prod | 52 | 3 | types: BriefObserver |
| `brief_hook_test.go` | test | 82 | 6 | Test: TestObserveBriefDisabledIsNoop, TestObserveBriefFailsOpen (+4 khác) |
| `chunk_floor_test.go` | test | 51 | 3 | Test: TestWithAnswerOnlyForAnswerTurn, TestTraceS6AdjacentChunkFilteredByFloor (+1 khác) |
| `claim.go` | prod | 253 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `claim_sources.go` | prod | 217 | 12 | Nội bộ/khai báo hằng hoặc gói |
| `claim_test.go` | test | 250 | 3 | Test: TestVerdictGap, TestPredicateStartQueryRound5 (+1 khác) |
| `confirm_claims.go` | prod | 203 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `confirm_mentions.go` | prod | 209 | 15 | Nội bộ/khai báo hằng hoặc gói |
| `context_k_test.go` | test | 59 | 3 | Test: TestContextKTheoPack, TestContextKOnlyForAnswerTurn (+1 khác) |
| `conversation.go` | prod | 213 | 5 | fn: NewMemoryHistory |
| `derived_calc.go` | prod | 185 | 8 | Nội bộ/khai báo hằng hoặc gói |
| `dlp_input_test.go` | test | 91 | 3 | Test: TestAnswerKnowledgeScrubsInputPIIBeforeOutboundCalls (+2 khác) |
| `draft_redaction_gate_test.go` | test | 116 | 4 | Test: TestDraftLedgerSettleMaskBeforeWhenTrim, TestDraftLedgerSettleNoChangeWhenWithoutGiDeMask (+2 khác) |
| `entity_mismatch.go` | prod | 97 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `entity_mismatch_test.go` | test | 40 | 1 | Test: TestUngroundedQueryAnchorsDetectsTrapEntitiesAndPercentages |
| `evidence.go` | prod | 41 | 1 | fn: Evidence |
| `execute_knowledge.go` | prod | 178 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `execute_metric.go` | prod | 202 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `grounded_fallback.go` | prod | 105 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `grounded_fallback_test.go` | test | 74 | 2 | Test: TestIsFidelityOnlyViolationsExactMap (+1 khác) |
| `hybrid_knowledge_test.go` | test | 72 | 4 | Test: TestHybridKnowledgeOnlyReturnsKnowledge, TestHybridKnowledgeByAnchorQuestion (+2 khác) |
| `intent_fallback.go` | prod | 231 | 12 | types: KnowledgeProbe; fn: KnowledgeProbeFor, Intent, Fallback |
| `intent_fallback_dlp_test.go` | test | 51 | 3 | Test: TestKnowledgeProbeSanitizesSecretBeforeRetrieve, TestCheckOutputPromptLeakBlocksCanaryAndSystemVerbatim (+1 khác) |
| `intent_fallback_test.go` | test | 65 | 4 | Test: TestKnowledgeProbeTrangThai, TestKnowledgeProbeDoPhu (+2 khác) |
| `knowledge_context.go` | prod | 97 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `knowledge_helpers.go` | prod | 187 | 14 | Nội bộ/khai báo hằng hoặc gói |
| `knowledge_stages.go` | prod | 232 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `media_parallel.go` | prod | 95 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `media_preprocess.go` | prod | 333 | 11 | types: VisionExtractor, FileAttachmentExtractor, AudioTranscriber |
| `media_preprocess_test.go` | test | 271 | 9 | Test: TestMediaCapabilityGateFailClosed, TestMediaVisionPreprocessAuditAndHistory (+7 khác) |
| `merge_boundaries_test.go` | test | 85 | 5 | Test: TestProbeMaDungTron, TestProbeGomSoHieuBang (+3 khác) |
| `merge_spans_test.go` | test | 124 | 8 | Test: TestMergeDerivedNumberImplicitPercent, TestMergeDerivedNumberRejectsResult0 (+6 khác) |
| `multi_question_test.go` | test | 96 | 4 | Test: TestKnowledgeMultiClaim, TestKnowledgeMultiClaimMissingClaim (+2 khác) |
| `number_kinds_test.go` | test | 216 | 5 | Test: TestNumberKindsS9Positive, TestNumberKindsS9Negative (+3 khác) |
| `output_intent.go` | prod | 64 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `output_intent_test.go` | test | 32 | 2 | Test: TestInferRequestedOutput, TestRequestedOutputPrefersExplicitField |
| `pipeline_hardening_test.go` | test | 66 | 2 | Test: TestPipelineHardeningHistoryConnectorAndEvidenceGuards (+1 khác) |
| `pre_llm_guards.go` | prod | 62 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `pre_llm_guards_test.go` | test | 25 | 1 | Test: TestNoAccentPromptInjectionAndLeadHandoff |
| `pre_llm_trace.go` | prod | 65 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `question_numbers_test.go` | test | 124 | 6 | Test: TestKnowledgeNumberQuestion, TestKnowledgeNumberQuestionMetricUserTyped (+4 khác) |
| `render.go` | prod | 233 | 16 | Nội bộ/khai báo hằng hoặc gói |
| `replay.go` | prod | 118 | 3 | fn: Replay |
| `rewrite_test.go` | test | 557 | 31 | Test: TestRewriteQueryNoFromKey, TestRewriteNoiContinue (+29 khác) |
| `rolemask_boundary_test.go` | test | 33 | 1 | Test: TestMaskEvidenceForLLMMasksPhonesWithoutMutatingOriginal |
| `route_executors.go` | prod | 133 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `route_tool.go` | prod | 86 | 1 | types: ToolExecutor |
| `scope_redact.go` | prod | 182 | 11 | Nội bộ/khai báo hằng hoặc gói |
| `scope_redact_test.go` | test | 173 | 6 | Test: TestScopeRedactorDungRieng, TestNewScopeRedactorKeyAndName (+4 khác) |
| `security_boundary.go` | prod | 71 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `structured_query_finalize_test.go` | test | 94 | 2 | Test: TestStructuredQueryFlowsThroughFinalizeOutcome (+1 khác) |
| `subject_check_test.go` | test | 163 | 8 | Test: TestKnowledgeCheckSubject, TestKnowledgeTemplateDraftModel (+6 khác) |
| `tier_regression_test.go` | test | 296 | 13 | Test: TestLabelReferences, TestEvidenceReturnTraceAndLabel (+11 khác) |
| `topic_test.go` | test | 52 | 2 | Test: TestKnowledgeTopic, TestKnowledgePart |
| `trace_decision_invariant_test.go` | test | 100 | 1 | Test: TestTraceDoesNotChangeDecision |
| `trace_delivery_test.go` | test | 136 | 6 | Test: TestTraceS10QueryGiaoIsTrimBeforeDecisionThenS10IsStepLechStartMoney, TestTraceS10QueryWriteInRecordIsTrimThenS10Lech (+4 khác) |
| `trace_fallback_test.go` | test | 150 | 9 | Test: TestFallbackS4WriteLyDoEachFast, TestKnowledgeProbeForDoPhuTheoPack (+7 khác) |
| `why.go` | prod | 324 | 13 | Nội bộ/khai báo hằng hoặc gói |
| `why_draft_test.go` | test | 257 | 9 | Test: TestTextDigestCountPeriodFromAndLamSachBefore, TestDraftHeadCat80KyTu (+7 khác) |
| `why_exec_steps.go` | prod | 180 | 15 | Nội bộ/khai báo hằng hoặc gói |
| `why_steps.go` | prod | 188 | 11 | Nội bộ/khai báo hằng hoặc gói |
| `why_test.go` | test | 361 | 12 | Test: TestGapMeaningDuMaChieu, TestExplainNormalizeKeepsEachManual (+10 khác) |

### `core/pipeline/evidence/` — 3 prod / 1 test · 361 dòng · 13 func
*Tiện ích xử lý bằng chứng, mở rộng viết tắt và hậu kiểm bản nháp*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `evidence_test.go` | test | 154 | 3 | Test: TestApplyDraftGuards, TestReferenceLabeling (+1 khác) |
| `guards.go` | prod | 23 | 1 | fn: ApplyDraftGuards |
| `reference.go` | prod | 32 | 2 | fn: IsReference, LabelReferences |
| `topic.go` | prod | 152 | 7 | types: SectionRef; fn: KnowledgePart, KnowledgeTopic, ExpandAbbr |

### `core/pipeline/ingress/` — 3 prod / 1 test · 295 dòng · 18 func
*Chuẩn hóa đầu vào kênh chat: BurstBuffer, MessageDeduper, speaker label*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `burst.go` | prod | 83 | 6 | types: BurstBuffer; fn: NewBurstBuffer, Add, FlushReady |
| `dedup.go` | prod | 67 | 2 | types: MessageDeduper; fn: NewMessageDeduper, SeenOrRecord |
| `ingress_test.go` | test | 47 | 3 | Test: TestBurstBufferMergesAndFlushes, TestMessageDeduper (+1 khác) |
| `speaker.go` | prod | 98 | 7 | fn: DefuseFakeSpeakerLabel, FormatSpeakerMessage |

### `core/pipeline/rewrite/` — 1 prod / 1 test · 260 dòng · 10 func
*Hợp đồng lịch sử hội thoại và viết lại câu hỏi*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `history.go` | prod | 156 | 7 | types: QueryRewriter, ConversationHistory, MemoryHistory; fn: NewMemoryHistory, SetMaxConversations, Len |
| `history_test.go` | test | 104 | 3 | Test: TestMemoryHistoryLRUZeroValueAndShrinking, TestMemoryHistoryTurnCapTenantIsolationAndConcurrency (+1 khác) |

### `core/planner/` — 1 prod / 1 test · 425 dòng · 16 func
*DAG code-first executor (GoFind sync): Executor `code` (0 token), budget, retry/fallback/replan*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `planner.go` | prod | 295 | 7 | types: Budget, FailurePolicy, Subtask; fn: Total, Validate, Run |
| `planner_test.go` | test | 130 | 9 | Test: TestValidateRejectsCycleAndBadDeps, TestCodeFirstZeroTokens (+7 khác) |

### `core/policy/` — 3 prod / 3 test · 1,222 dòng · 44 func
*RBAC Default-Deny, quyền theo tenant và phạm vi bản ghi (`record_access`)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `capabilities.go` | prod | 246 | 9 | types: CapabilityDecision; fn: ParseAgentType, ParseAgentStatus, ParseSourceType |
| `capabilities_test.go` | test | 247 | 3 | Test: TestCapabilitiesForAndHasScopeAllRespectDelegation, TestExplainAccess (+1 khác) |
| `policy.go` | prod | 327 | 19 | types: RoleDef, Config, Policy; fn: Valid, New, Compile |
| `policy_edge_cases_test.go` | test | 101 | 2 | Test: TestPolicySetRoleSynchronizesCompiledIndexAndEdgeCases, TestPolicyInScopeDeepLineageFailClosedAndConcurrency |
| `policy_test.go` | test | 131 | 5 | Test: TestPolicyValidate, TestPolicyAllowsDefaultDenyAndDelegation (+3 khác) |
| `record_access.go` | prod | 170 | 6 | types: ManualShareGrant, RecordAccessInput, RecordAccessDecision; fn: ParseAccessLevel, Rank, Satisfies |

### `core/proactive/` — 1 prod / 1 test · 161 dòng · 7 func
*4 tầng rủi ro + 5 loại mơ hồ + ma trận Risk×Certainty (GoFind sync, tối đa 1 câu hỏi/lượt)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `proactive.go` | prod | 110 | 2 | types: Ambiguity, Question, Decision; fn: ActionTier, Decide |
| `proactive_test.go` | test | 51 | 5 | Test: TestAlwaysAtMostOneQuestion, TestConflictWinsEverywhere (+3 khác) |

### `core/qa/` — 1 prod / 2 test · 214 dòng · 11 func
*QA controls (header `X-EAIS-Now`, `X-EAIS-Task-ID`) và bộ fixture adversarial/injection*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `helpers_test.go` | test | 7 | 1 | Helper/fixture cho kiểm thử |
| `qa.go` | prod | 54 | 2 | fn: Middleware |
| `qa_test.go` | test | 153 | 8 | Test: TestFixtureNoFullPhoneReachesLLMOrGuest, TestFixtureInjectionRecordsAreBlockedAsToolOutput (+6 khác) |

### `core/telemetry/` — 2 prod / 2 test · 401 dòng · 22 func
*Nhật ký thực thi & token JSON theo schema GoFind, bắt buộc scrubber DLP*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `gateway.go` | prod | 57 | 3 | types: Gateway; fn: WithTask, TaskFrom, Generate |
| `gateway_test.go` | test | 80 | 4 | Test: TestGatewayRecordsProviderUsageAndTaskTag, TestGatewayMarksEstimatedAndRecordsErrors (+2 khác) |
| `telemetry.go` | prod | 202 | 11 | types: Call, Subtask, Totals; fn: New, SetTask, RecordCall |
| `telemetry_test.go` | test | 62 | 4 | Test: TestRecordAndTotals, TestExportScrubsSecrets (+2 khác) |

### `core/tenant/` — 5 prod / 7 test · 1,605 dòng · 80 func
*Nạp pack tenant bất biến, registry có trần 1000 tenant, reload*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `answer_mode_test.go` | test | 83 | 3 | Test: TestPackAnswerModeValidation, TestPackAnswerPromptValidation (+1 khác) |
| `bundle.go` | prod | 172 | 24 | fn: LoadFromBundle, NewMemoryPackFS, ReadPackFiles |
| `bundle_test.go` | test | 76 | 3 | Test: TestLoadFromBundleParityWithDiskLoad, TestLoadFromBundleRejectsEmptyPackFiles (+1 khác) |
| `exclusive_subjects_test.go` | test | 74 | 3 | Test: TestLoadPackExclusiveSubjects, TestLoadPackModelTemplates (+1 khác) |
| `knowledge_fallback_test.go` | test | 67 | 3 | Test: TestLoadPackKnowledgeFallback, TestLoadPackKnowledgeFallbackMinCover (+1 khác) |
| `pack.go` | prod | 338 | 11 | types: Runtime; fn: Now, Load, LoadFS |
| `pack_test.go` | test | 284 | 12 | Test: TestLoadValidPack, TestPackVersionChangesOnContentEdit (+10 khác) |
| `registry.go` | prod | 145 | 8 | types: ConfigSyncStore, ActiveTenantLister, TenantRegistry; fn: NewTenantRegistry, Register, Get |
| `registry_test.go` | test | 66 | 3 | Test: TestTenantRegistryLoadSyncAndIdempotentReload (+2 khác) |
| `subjects.go` | prod | 50 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `templates.go` | prod | 187 | 8 | fn: AllowedPlaceholderNames, IsAllowedPlaceholder |
| `tenant_hardening_test.go` | test | 63 | 1 | Test: TestTenantRuntimeNowPlaceholdersAndIntentOptions |

### `core/tenant/meta/` — 3 prod / 5 test · 812 dòng · 28 func
*Schema metadata của tenant pack và giải mã strict*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `meta.go` | prod | 172 | 8 | types: InputCapabilitiesConfig, OutputCapabilitiesConfig, BotCapabilitiesConfig; fn: EffectiveCapabilities, ExpertMode, Read |
| `meta_edge_cases_test.go` | test | 73 | 1 | Test: TestMetaReadHashAndValidationEdgeCases |
| `meta_fs.go` | prod | 122 | 5 | fn: ReadFS, DecodeStrictFS, HashFS |
| `meta_hardening_test.go` | test | 58 | 1 | Test: TestValidateCalibrationAndRAGConfigEdgeCases |
| `meta_test.go` | test | 111 | 5 | Test: TestMetaHasNoInternalEngineImports, TestMetaKnowledgeKBounds (+3 khác) |
| `rag_config.go` | prod | 118 | 2 | types: DLPRuleConfig, BoostRuleConfig |
| `rag_config_test.go` | test | 93 | 3 | Test: TestReadAcceptsValidRAGConfig, TestReadRejectsInvalidRAGConfig (+1 khác) |
| `rerank_thresholds_test.go` | test | 65 | 3 | Test: TestMetaRerankThresholdsValid, TestMetaRerankThresholdsInvalid (+1 khác) |

### `core/tenant/overlay/` — 3 prod / 4 test · 882 dòng · 31 func
*Overlay bản nháp cấu hình tenant + version store*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `diff.go` | prod | 120 | 6 | types: FieldDiff; fn: DiffBundles |
| `diff_test.go` | test | 60 | 1 | Test: TestDiffBundlesCoversAllFields |
| `lint.go` | prod | 145 | 5 | types: LintFinding, LintReport; fn: HasErrors, MaskSecret, LintBundle |
| `lint_test.go` | test | 87 | 1 | Test: TestLintBundleSecretHygieneAndFalsePositiveGuards |
| `overlay.go` | prod | 278 | 15 | types: ConfigBundle, ContextOverlay, VersionSnapshot; fn: Clone, Hash, Validate |
| `overlay_hardening_test.go` | test | 136 | 2 | Test: TestOverlayDigestDeepCloneDiffAndValidation, TestVersionStoreCurrentIsolationErrorsAndConcurrency |
| `overlay_test.go` | test | 56 | 1 | Test: TestOverlayGateContextAndVersionStore |

### `data/entityresolution/` — 1 prod / 1 test · 562 dòng · 23 func
*Nhận diện & giải nhập nhằng thực thể (có cache `CompiledIndex`)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `resolver.go` | prod | 323 | 11 | types: Alias, Entity, Directory; fn: Compile, Resolve, Resolve |
| `resolver_test.go` | test | 239 | 12 | Test: TestKey, TestResolve (+10 khác) |

### `data/ingestion/` — 15 prod / 13 test · 4,392 dòng · 144 func
*Đọc/chuẩn hóa PDF, DOCX, XLSX, PPTX, TXT, attachment extractor, dedup, quarantine*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `attachment_extractor.go` | prod | 156 | 6 | types: AttachmentExtractor; fn: NewAttachmentExtractor, ExtractFile |
| `attachment_extractor_test.go` | test | 37 | 1 | Test: TestAttachmentExtractorDataURIAndSSRFGuard |
| `bridge.go` | prod | 40 | 2 | fn: LoadDirectory, Facts |
| `classifier.go` | prod | 131 | 6 | types: Classification, MessageClassifier, RuleMessageClassifier; fn: NewRuleMessageClassifier, Classify |
| `conformer.go` | prod | 248 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `dedup.go` | prod | 118 | 5 | types: Deduplicator; fn: NewDeduplicator, MarkKey, CheckTR2 |
| `dedup_test.go` | test | 66 | 2 | Test: TestDuplicateRecordAcrossTwoFilesCountedOnce, TestResentMessageWithinWindowNotDoubleCounted |
| `docx_markdown.go` | prod | 345 | 10 | fn: ParseDOCX |
| `docx_markdown_test.go` | test | 120 | 5 | Test: TestParseDOCXExtractsHeadingsParagraphsAndTables, TestParseDOCXRejectsInvalidInput (+3 khác) |
| `docx_stream.go` | prod | 29 | 1 | fn: ParseDOCXFile |
| `ingest.go` | prod | 231 | 6 | types: Observation, Quarantine, Result; fn: Run, Ingest |
| `ingest_test.go` | test | 294 | 6 | Test: TestIngestFiveFormatsToObservationsOrQuarantine, TestLoadSourcesRejectsBrokenMaps (+4 khác) |
| `ingestion_hardening_test.go` | test | 77 | 1 | Test: TestPathTraversalPDFNilExtractorDedupAndJobsHardening |
| `job_store.go` | prod | 128 | 4 | types: JobStore, FileJobStore; fn: NewFileJobStore, LoadAll, Save |
| `jobs.go` | prod | 165 | 9 | types: Job, JobRegistry; fn: NewJobRegistry, Create, MarkRunning |
| `jobs_test.go` | test | 53 | 1 | Test: TestJobRegistryLifecycleAndTenantIsolation |
| `missing_empty_test.go` | test | 190 | 9 | Test: TestDeclaredSourceMissingFileStopsIngest, TestMissingRequiredInputFileStopsIngest (+7 khác) |
| `notes_test.go` | test | 81 | 2 | Test: TestFactPreservesInferenceNote, TestFactPreservesInferenceNoteViaPG |
| `pdf_reader.go` | prod | 222 | 7 | types: TextExtractor, ContextTextExtractor, PdfToText; fn: Write, String, PDFTextContext |
| `pdf_xlsx_cleanup_test.go` | test | 280 | 8 | Test: TestParseXLSXHorizontalAndVerticalMergesWithEmptyColumnPruning, TestParseXLSXSkipsHiddenSheets (+6 khác) |
| `pptx_markdown.go` | prod | 187 | 4 | fn: ParsePPTXFile, ParsePPTX |
| `provenance_test.go` | test | 119 | 3 | Test: TestFactPreservesReporterAndTimestamp, TestFactPreservesProvenanceViaPG (+1 khác) |
| `readers.go` | prod | 283 | 16 | types: ReaderRegistry; fn: NewReaderRegistry, Register, Has |
| `schema_test.go` | test | 130 | 3 | Test: TestPackDeclaredCatalogSchema, TestMalformedCatalogSchemaRejected (+1 khác) |
| `security_invariants_test.go` | test | 137 | 6 | Test: TestPhase1Fix2_ReaderRegistryOCP, TestPhase1Fix3_ExcelVerticalMergedCells (+4 khác) |
| `sources.go` | prod | 192 | 4 | types: FileSpec, SourceSpec, EntityList; fn: EffectiveResendWindow, LoadSources, LoadSourcesBytes |
| `xlsx_markdown.go` | prod | 251 | 7 | fn: ParseXLSXFile |
| `xlsx_markdown_test.go` | test | 82 | 3 | Test: TestParseXLSXFilePropagatesVerticalMergesAndExcludesSheets, TestRenderXLSXSheetSwitchesToRowCardsForWideSheets (+1 khác) |

### `data/normalization/` — 16 prod / 15 test · 5,778 dòng · 227 func
*Chuẩn hóa Unicode, lexicon biên dịch sẵn, ngày/giờ, số chữ tiếng Việt*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `clause_context.go` | prod | 189 | 13 | types: Asks; fn: Empty, Timed, AsksOf |
| `clause_context_test.go` | test | 107 | 4 | Test: TestAsksOf, TestAsksMissing (+2 khác) |
| `clock.go` | prod | 128 | 8 | Nội bộ/khai báo hằng hoặc gói |
| `date.go` | prod | 206 | 11 | Nội bộ/khai báo hằng hoặc gói |
| `day_month.go` | prod | 184 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `engine.go` | prod | 265 | 12 | types: Options; fn: MultiplierAliases, Normalize, Raw |
| `engine_formats_test.go` | test | 90 | 5 | Test: TestConfusableCharsFoldedToCanonical, TestInvisibleCharsDoNotSplitNumbers (+3 khác) |
| `engine_invalid_dates_test.go` | test | 74 | 3 | Test: TestInvalidDatesRecorded, TestValidDatesAndNumbersNotFlaggedInvalid (+1 khác) |
| `engine_regression_r_test.go` | test | 278 | 9 | Test: TestSpelledMonthYearPreservesYear, TestDailyRateNotParsedAsSpecificDate (+7 khác) |
| `engine_regression_test.go` | test | 467 | 22 | Test: TestTwoDigitYearAndDotDashDates, TestExtendedDateRequiresLeadingDayWord (+20 khác) |
| `engine_space_thousands_test.go` | test | 217 | 6 | Test: TestSpaceSeparatedThousands, TestUncertainSpaceThousandsMidText (+4 khác) |
| `engine_test.go` | test | 251 | 8 | Test: TestNormalizeVectors, TestCanonicalTextReplacesNormalizedForms (+6 khác) |
| `lexicon.go` | prod | 204 | 5 | types: Lexicon, UnitDef, MultiplierDef; fn: Compile |
| `lexicon_compile.go` | prod | 176 | 10 | fn: Unit, Units, UnitsOf |
| `matchers.go` | prod | 212 | 10 | fn: SpaceGroup, UncertainGroup, GroupSplitsName |
| `multidomain_proof_test.go` | test | 172 | 1 | Test: TestMultiDomainNormalizationProof |
| `normalization_hardening_test.go` | test | 59 | 1 | Test: TestNormalizationOverflowSignedValuesClockAndClauseContext |
| `number_phrases_test.go` | test | 188 | 3 | Test: TestNumberPhraseWithoutMultiplier, TestStandaloneScaleWordAsShorthand (+1 khác) |
| `numparse.go` | prod | 80 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `numwords_parser.go` | prod | 184 | 3 | fn: HasNumberWord |
| `numwords_vi.go` | prod | 189 | 9 | fn: AmbiguousNumberWords, HasThousandsWord |
| `pack_nouns_context_test.go` | test | 51 | 1 | Test: TestConstructionPackLabelAndCountNouns |
| `pack_nouns_test.go` | test | 57 | 1 | Test: TestPackDeclaredLabelAndCountNouns |
| `parts_test.go` | test | 201 | 7 | Test: TestParseLocaleNumber, TestParseViNumberWords (+5 khác) |
| `postprocess.go` | prod | 137 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `qualifier.go` | prod | 255 | 11 | types: Qualifier; fn: PeriodWordBefore, PeriodQualifier, LabelContext |
| `question_split.go` | prod | 159 | 9 | fn: SplitQuestions, ContentWords, CoveredBy |
| `ratio_words_test.go` | test | 65 | 2 | Test: TestRatioPhraseDoesNotEmitBillion, TestRatioABNotParsedAsDateTime |
| `stress_cases_test.go` | test | 446 | 3 | Test: TestNormalization30RealWorldCases, TestPackApproxSymbolMarkers (+1 khác) |
| `text.go` | prod | 284 | 20 | fn: NFC, FoldRune, Fold |
| `unit_match.go` | prod | 203 | 10 | Nội bộ/khai báo hằng hoặc gói |

### `data/sourceoftruth/` — 3 prod / 3 test · 1,236 dòng · 45 func
*Kho sự thật gốc, tính toán suy dẫn và truy vấn chính xác*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `catalog.go` | prod | 259 | 11 | types: MetricDef, SourceRank, DerivedDef; fn: SourceLabel, Compile, InRange |
| `catalog_test.go` | test | 173 | 4 | Test: TestSourceOfTruthCatalogAndErrorEdgeCases, TestSourceOfTruthBoundsDerivedCollisionsCalendarAndTieBreak (+2 khác) |
| `derive.go` | prod | 215 | 10 | fn: PeriodKey, Derive, CompareID |
| `derive_test.go` | test | 50 | 1 | Test: TestDerivedDifferenceRequiresBothOperands |
| `query.go` | prod | 212 | 3 | types: Observation, Fact, Store; fn: Query |
| `query_test.go` | test | 327 | 16 | Test: TestSameSourceSameDayAggregates, TestDifferentSourcesReconciledByAuthority (+14 khác) |

### `db/` — 1 prod / 0 test · 6 dòng · 0 func
*Embed thư mục SQL migrations (`db/migrations/`)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `migrations.go` | prod | 6 | 0 | Nội bộ/khai báo hằng hoặc gói |

### `evals/` — 7 prod / 7 test · 2,650 dòng · 112 func
*Bộ đánh giá hồi quy, thống kê G7 release gate, validate Win suite*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `cases.go` | prod | 110 | 5 | fn: Load, Validate, Categories |
| `cases_test.go` | test | 57 | 2 | Test: TestDropCaseTenantValidContract, TestKiemCaChanCaHong |
| `gate.go` | prod | 160 | 14 | types: GateMetrics, GateViolation, EvalRule; fn: PassRate, Name, Check |
| `gate_test.go` | test | 68 | 5 | Test: TestEvalGatePassesAndDetectsViolations, TestEvalGateSupportsOCPRegistration (+3 khác) |
| `oracle_contract_test.go` | test | 83 | 1 | Test: TestSealedOracleInvariantsContract |
| `release_gate.go` | prod | 265 | 6 | types: G7Class, G7McNemarResult, G7Rule; fn: Rule, CompareG7 |
| `release_gate_attack_test.go` | test | 82 | 1 | Test: TestG7ScorerAttacks |
| `release_gate_eval.go` | prod | 270 | 16 | fn: McNemarExact, Format, G7ContentReport |
| `release_gate_report.go` | prod | 234 | 11 | types: G7CounterConfig, G7Counter, G7Counts; fn: NewG7Counter, Leaks, Unsupported |
| `release_gate_test.go` | test | 772 | 30 | Test: TestCompareG7EachRuleBlocksAlone, TestCompareG7UsesMedianOfThreeRuns (+28 khác) |
| `runner.go` | prod | 194 | 7 | types: Asker, ModelCounter, CaseResult; fn: RunWin, ByClass, Summary |
| `runner_test.go` | test | 120 | 8 | Test: TestRunWinCatchesEachKindOfWrongAnswer, TestRunWinChamSoLanGoiModel (+6 khác) |
| `win.go` | prod | 139 | 3 | types: WinSuite, WinCase, WinExpect; fn: LoadWinSuite, ValidateWinSuite, WinGateCounts |
| `win_test.go` | test | 96 | 3 | Test: TestWinCaseFilesAreValid, TestWinGatesBlockBadSuites (+1 khác) |

### `evals/baseline/` — 1 prod / 1 test · 376 dòng · 18 func
*So sánh kết quả với baseline cố định*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `baseline.go` | prod | 86 | 4 | types: RAG; fn: New, Ask, ModelCalls |
| `baseline_test.go` | test | 290 | 14 | Test: TestAskCallsModelExactlyOncePerQuestion, TestAskDoesNotFilterByRole (+12 khác) |

### `evals/mcnemar/` — 1 prod / 1 test · 185 dòng · 6 func
*Kiểm định thống kê McNemar giữa 2 phiên bản*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `main.go` | prod | 108 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `main_test.go` | test | 77 | 3 | Test: TestMcNemarExactDerivedNumberTay, TestMcNemarCompoundTwoFile (+1 khác) |

### `evals/rag/` — 5 prod / 14 test · 4,846 dòng · 147 func
*Metric RAG (faithfulness, precision@k, relevance) và semantic release gate*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `case_study_check_test.go` | test | 123 | 2 | Test: TestMapDropQuery, TestDanhGiaTangSai |
| `case_study_holdout_test.go` | test | 369 | 11 | Test: TestReadDropHoldout, TestDanhPriceHoldout (+9 khác) |
| `case_study_infra_test.go` | test | 111 | 4 | Test: TestInfraUnscoredAllowed, TestDauCauHinh (+2 khác) |
| `case_study_test.go` | test | 1512 | 52 | Test: TestCaseStudy, TestRAGASMetrics (+50 khác) |
| `comparison_test.go` | test | 193 | 7 | Test: TestCompareThreeHe, TestCompareThreeHeTrenS7 (+5 khác) |
| `decision_test.go` | test | 406 | 15 | Test: TestSlowChunk, TestDecisionPrice (+13 khác) |
| `doc.go` | prod | 1 | 0 | Nội bộ/khai báo hằng hoặc gói |
| `evidence_selection_test.go` | test | 355 | 14 | Test: TestS7DropPhatTrien, TestS7DropPhatTrienViaPG (+12 khác) |
| `failure_probes.go` | prod | 48 | 1 | fn: LoadFailureProbes |
| `html_report.go` | prod | 188 | 2 | types: DocumentEvalEntry, QueryEvalEntry, CategoryScore; fn: ComputeBatchSummary, RenderHTMLReport |
| `html_report_test.go` | test | 77 | 2 | Test: TestRenderHTMLReportSummaryCategoriesAndXSSEscaping, TestRAGASMetricsEdgeCases |
| `intent_routing_test.go` | test | 363 | 11 | Test: TestS4PhuongAn, TestChamS4 (+9 khác) |
| `pg_test.go` | test | 124 | 2 | Test: TestCaseKnowledgeViaPG, TestScopeViaPG |
| `ragas_metrics.go` | prod | 58 | 3 | fn: ContextPrecisionAtK, FaithfulnessScore, AnswerRelevanceCosine |
| `ragcases_test.go` | test | 218 | 8 | Test: TestCaseKnowledge (+7 khác) |
| `real_engine_test.go` | test | 145 | 2 | Test: TestRealEngine (+1 khác) |
| `scale_test.go` | test | 92 | 3 | Helper/fixture cho kiểm thử |
| `semantic_verifier.go` | prod | 322 | 3 | types: SemanticProbe, ReleaseGatePolicy, ReleaseGateVerdict; fn: RunSemanticReleaseGate, RunSemanticReleaseGateWithDeps |
| `semantic_verifier_test.go` | test | 141 | 5 | Test: TestRunSemanticReleaseGateWithLive5StepDeps, TestLoadFailureProbesAndNDCGRank2 (+3 khác) |

### `evals/redteam/` — 3 prod / 1 test · 229 dòng · 12 func
*Kiểm thử đối kháng live (LLM adversarial) và pairwise judge*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `live_redteam.go` | prod | 105 | 2 | types: LiveAttackResult, LiveReport; fn: AllBlocked, RunLiveAdversarialSuite |
| `pairwise_judge.go` | prod | 23 | 1 | fn: ResolvePositionBiasFree |
| `redteam.go` | prod | 85 | 8 | types: AttackProbe, Report; fn: AllBlocked, RunDefaultSuite |
| `redteam_test.go` | test | 16 | 1 | Test: TestRunDefaultRedTeamSuiteBlocksAllProbes |

### `execution/approvals/` — 3 prod / 1 test · 387 dòng · 15 func
*State machine duyệt 4 mắt HITL (người đề xuất ≠ người duyệt)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `approvals_test.go` | test | 127 | 4 | Test: TestMemoryStoreLifecycleAndFourEyes, TestMemoryStoreDeepClonesPayloadAndErrorReturns (+2 khác) |
| `memory.go` | prod | 115 | 4 | types: MemoryStore; fn: NewMemoryStore, Submit, List |
| `registry.go` | prod | 51 | 3 | types: ActionResult, ActionRegistry; fn: NewActionRegistry, RegisterPrefix, Execute |
| `types.go` | prod | 94 | 4 | types: Record, Store; fn: ValidateDecision, CloneRecord |

### `execution/confirmtoken/` — 1 prod / 1 test · 289 dòng · 16 func
*One-time confirmation token HMAC gắn chặt bộ tham số (GoFind sync)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `confirmtoken.go` | prod | 178 | 9 | types: Binding, Event, Record; fn: NewMemoryStore, Put, Consume |
| `confirmtoken_test.go` | test | 111 | 7 | Test: TestHappyPathOnceOnly, TestEditedParamsInvalidatesToken (+5 khác) |

### `execution/dataguard/` — 5 prod / 2 test · 1,165 dòng · 35 func
*Kiểm soát truy vấn và ghi đa engine (Postgres, MySQL, MongoDB)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `driver.go` | prod | 127 | 1 | types: PicklistOption, LogicalField, LogicalRelation; fn: Valid |
| `harness_composer.go` | prod | 319 | 8 | types: BotSkill, BotTemplateHint, BotHarnessSpec; fn: ComposeBotHarness, FormatLogicalSchemaPrompt |
| `harness_composer_test.go` | test | 155 | 4 | Test: TestGenericMetadataAdapterCompilesDialectPhysicalPaths, TestComposeBotHarnessEnforcesBudgetCap (+2 khác) |
| `metadata_generic.go` | prod | 265 | 6 | types: GenericFieldDef, GenericModuleDef, GenericMetadataSnapshot; fn: NewGenericMetadataAdapter, LoadSchema, CompilePhysicalPath |
| `registry.go` | prod | 67 | 4 | types: DriverRegistry; fn: NewDriverRegistry, Register, Get |
| `registry_test.go` | test | 72 | 7 | Test: TestDriverRegistryLifecycle (+6 khác) |
| `write_guard.go` | prod | 160 | 5 | types: WritePlan, WriteDecision; fn: ValidateWritePlan |

### `execution/dataguard/mongodb/` — 1 prod / 1 test · 263 dòng · 13 func
*Adapter validate/chạy MongoDB*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `driver.go` | prod | 206 | 11 | types: Executor, Driver; fn: NewDriver, Engine, Introspect |
| `driver_test.go` | test | 57 | 2 | Test: TestMongoDBDriverValidation, TestMongoDBDriverFailClosed |

### `execution/dataguard/mysql/` — 1 prod / 1 test · 203 dòng · 10 func
*Adapter validate/chạy MySQL*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `driver.go` | prod | 146 | 8 | types: Executor, Driver; fn: NewDriver, Engine, Introspect |
| `driver_test.go` | test | 57 | 2 | Test: TestMySQLDriverValidation, TestMySQLDriverFailClosed |

### `execution/dataguard/postgres/` — 1 prod / 1 test · 163 dòng · 9 func
*Adapter validate/chạy PostgreSQL*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `driver.go` | prod | 99 | 7 | types: Executor, Driver; fn: NewDriver, Engine, Introspect |
| `driver_test.go` | test | 64 | 2 | Test: TestPostgresDriverValidateQuery, TestPostgresDriverFailClosedWithoutDependencies |

### `execution/discrepancy/` — 9 prod / 13 test · 8,585 dòng · 397 func
*State machine xử lý phiếu lệch số C0–C7*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `config.go` | prod | 144 | 6 | types: Tool, Tools; fn: Get, Names, LoadTools |
| `config_test.go` | test | 140 | 6 | Test: TestLoadToolsValidMockPack, TestLoadToolsRuleIngest (+4 khác) |
| `contract.go` | prod | 166 | 6 | types: Request, Operand, Ticket; fn: HTTPStatus, FaultClass, MarshalJSON |
| `contract_test.go` | test | 199 | 8 | Test: TestReasonCodesTable, TestDoneAndFaultClass (+6 khác) |
| `executor.go` | prod | 141 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `fake_test.go` | test | 742 | 48 | Helper/fixture cho kiểm thử |
| `fault_injection_test.go` | test | 564 | 36 | Test: TestFaultInjection_NinePoints, TestFaultInjection_TriggersOnce (+34 khác) |
| `idempotency.go` | prod | 44 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `pg_hook_test.go` | test | 314 | 23 | Helper/fixture cho kiểm thử |
| `pg_wire_test.go` | test | 231 | 13 | Helper/fixture cho kiểm thử |
| `pgticket_dev_test.go` | test | 513 | 21 | Test: TestPG_A01_SequentialResend_Replays, TestPG_A02_ConcurrentResendF7_SingleTicket (+19 khác) |
| `pipeline.go` | prod | 316 | 15 | fn: New, Run, Malformed |
| `pipeline_cases_test.go` | test | 1171 | 54 | Test: TestA25_QueryPipeline_DoesNotClaimTicketCreated, TestA29C_PermissionDeniedTrace_HidesMissingVsOutOfScope (+52 khác) |
| `pipeline_test.go` | test | 860 | 34 | Test: TestA01_SequentialResend_Replays, TestA02_ConcurrentResendF7_SingleTicket (+32 khác) |
| `rules.go` | prod | 208 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `runner_holdout_test.go` | test | 83 | 1 | Test: TestRunner_HoldoutSuite |
| `runner_selftest_test.go` | test | 415 | 15 | Test: TestRunnerValidCasesHaveNoShapeErrors, TestRunner_InvalidCaseShapeFails (+13 khác) |
| `runner_test.go` | test | 1612 | 66 | Test: TestMain, TestRunner_DevCasesMemory (+64 khác) |
| `trace.go` | prod | 64 | 3 | fn: NewRecord |
| `trace_test.go` | test | 260 | 7 | Test: TestNewRecord_DoneOutcome, TestNewRecord_AllOutcomes (+5 khác) |
| `types.go` | prod | 183 | 0 | types: Step, Outcome, Caller |
| `verify_audit.go` | prod | 215 | 18 | Nội bộ/khai báo hằng hoặc gói |

### `execution/mcp/` — 3 prod / 2 test · 730 dòng · 23 func
*MCP JSON-RPC server/client kèm runtime `InputSchema` validation*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `adapter.go` | prod | 260 | 10 | types: ToolSchema, ToolSpec, Adapter; fn: NewAdapter, RegisterTool, ListTools |
| `adapter_test.go` | test | 171 | 4 | Test: TestMCPAdapterListsBuiltinsAndEnforcesPrincipalValidation, TestMCPAdapterSearchAndExactTableCalculationRespectACL (+2 khác) |
| `jsonrpc.go` | prod | 130 | 4 | fn: HandleJSONRPC |
| `jsonrpc_test.go` | test | 63 | 1 | Test: TestHandleJSONRPCProtocolMethods |
| `schema_validate.go` | prod | 106 | 4 | Nội bộ/khai báo hằng hoặc gói |

### `execution/quota/` — 2 prod / 1 test · 390 dòng · 15 func
*Đo lường quota, giới hạn tốc độ và gộp tin nhắn burst*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `coalescer.go` | prod | 146 | 5 | types: CoalesceResult, MessageCoalescer; fn: NewMessageCoalescer, Submit, DedupeJoin |
| `meter.go` | prod | 103 | 6 | types: ConsumeDecision, QuotaConfig, Meter; fn: NewMeter, SetWalletBalance, BlockedCount |
| `quota_test.go` | test | 141 | 4 | Test: TestMeterQuotaOverageAndRollback, TestMessageCoalescerAndHistoryHelpers (+2 khác) |

### `execution/reconcile/` — 15 prod / 11 test · 6,212 dòng · 341 func
*Đối soát số liệu tất định bằng `*big.Rat`*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `backend.go` | prod | 166 | 26 | types: Txn, Backend, BackendStore; fn: IsRelockError, NewBackendStore, SetAfterSlotRead |
| `batch_reconcile.go` | prod | 174 | 6 | types: BatchEntry, BatchMismatch, BatchReconcileResult; fn: ReconcileBatch |
| `batch_reconcile_test.go` | test | 47 | 2 | Test: TestReconcileBatchExactBigRat, TestReconcileBatchValidationErrors |
| `decide.go` | prod | 209 | 15 | fn: Error, Unwrap, Unwrap |
| `decide_apply.go` | prod | 176 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `dedup_conflict.go` | prod | 76 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `dedup_conflict_test.go` | test | 293 | 11 | Test: TestLC21_TR1_SameKeySameContent_Duplicate, TestLC22_TR2_DifferentIDSameContentTimeSender_Duplicate (+9 khác) |
| `doc.go` | prod | 1 | 0 | Nội bộ/khai báo hằng hoặc gói |
| `engine.go` | prod | 220 | 13 | fn: Error |
| `engine_helpers.go` | prod | 99 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `engine_ops.go` | prod | 260 | 17 | Nội bộ/khai báo hằng hoặc gói |
| `helpers_test.go` | test | 210 | 29 | Helper/fixture cho kiểm thử |
| `lc_map_test.go` | test | 80 | 2 | Test: TestLCMap_EveryCaseClassHasAtLeastOneTest (+1 khác) |
| `memory.go` | prod | 240 | 25 | types: Memory; fn: NewMemory, Deliver, DeliverBatch |
| `normalize.go` | prod | 50 | 5 | fn: NormalizeText, MakeUnitKey |
| `normalize_test.go` | test | 116 | 4 | Test: TestNormalizeText_5_2, TestMakeUnitKey_2_4 (+2 khác) |
| `pg_test.go` | test | 622 | 34 | Test: TestPGSchema_RLSAndPermissionOnlyAdd, TestPGMigration_IdempotentRerun (+32 khác) |
| `reconcile_pipeline_test.go` | test | 342 | 14 | Test: TestReasonCodes_CompleteClosedSet, TestLC07_InputWithoutFieldTenant (+12 khác) |
| `settle.go` | prod | 195 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `settle_exhaust_test.go` | test | 171 | 4 | Test: TestR601_ExhaustiveStateSpaceThreeVersions (+3 khác) |
| `settle_lock_test.go` | test | 349 | 15 | Test: TestOrderedLocks_AlwaysAcquiredInAscendingOrder, TestOrderedLocks_AmendToSmallerSlotKey_RelockSucceeds (+13 khác) |
| `settle_prop_test.go` | test | 587 | 24 | Test: TestR601_StrictInvariants_AfterEveryRandomEvent, TestR601_RandomSequenceWithAllGroupExitPaths (+22 khác) |
| `settle_test.go` | test | 1012 | 52 | Test: TestLC24_ResendWithinWindow_HeldPossibleDuplicate, TestLC25_DifferentSenderWithinWindow_HeldAtBoundaryW (+50 khác) |
| `store.go` | prod | 151 | 11 | types: StaleDecisionError, Options, Command; fn: Error, Is, BuildReceipt |
| `types.go` | prod | 207 | 3 | types: Quantity, Attachment, Verdict; fn: Outcome, AllReasons, ReasonsOf |
| `types_methods.go` | prod | 159 | 7 | types: DeliveryEntry, HistoryEntry, Total |

### `execution/sqlguard/` — 19 prod / 9 test · 5,152 dòng · 172 func
*SQLGuard 4 lớp, templates an toàn, write preview, row-scope, cost ceiling*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `column_guard.go` | prod | 235 | 9 | types: SQLExplainer; fn: ExtractGeneratedSQL, ExtractGeneratedPlan |
| `diagnostic.go` | prod | 30 | 1 | types: SQLDiagnostic; fn: QueryReadOnly |
| `guard.go` | prod | 281 | 9 | types: Options, PreparedQuery; fn: Prepare, WrapReadOnlyLimit, CheckStarAgainstTables |
| `guard_fuzz_test.go` | test | 43 | 1 | Test: FuzzSQLGuardReadOnlyInvariants |
| `guard_test.go` | test | 274 | 8 | Test: TestPrepareAllowsReadOnlyAndBindsTemplates, TestPrepareBlocksAttacksAndEscapeBypass (+6 khác) |
| `intent_policy.go` | prod | 289 | 14 | types: SessionOverrides, TurnIntent; fn: ClassifyTurnIntent, ResolveSessionOverrides, FormatActiveOverrides |
| `lexer.go` | prod | 284 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `natural_language_to_sql.go` | prod | 328 | 4 | types: ColumnSchema, TableSchema, JoinRelation; fn: FilterSchema, MergeSchemaSemantic, FormatSchemaPrompt |
| `natural_language_to_sql_test.go` | test | 213 | 8 | Test: TestFilterSchemaStripsSensitiveColumnsAndUnlistedTables, TestGenerateAndValidateSQLHappyPathAndRowScrub (+6 khác) |
| `pack_store.go` | prod | 62 | 4 | types: SQLPack, SQLPackStore; fn: SchemaSnapshot, NewSQLPackStore, Save |
| `pack_validate.go` | prod | 94 | 3 | fn: Validate, ExtractRowScopeFilters |
| `pack_validate_test.go` | test | 49 | 1 | Test: TestSQLPackValidateInvariants |
| `plan_cache.go` | prod | 81 | 5 | types: SQLPlanCache; fn: NewSQLPlanCache, Get, Set |
| `policy.go` | prod | 152 | 6 | fn: ParseWritePolicy, ValidateSQLWithPolicy |
| `policy_test.go` | test | 82 | 1 | Test: TestValidateSQLWithPolicy |
| `row_scope.go` | prod | 257 | 12 | fn: VerifyRowScope |
| `row_scope_test.go` | test | 91 | 3 | Test: TestVerifyRowScopeBlocksAdversarialBypasses, TestPlanSQLWorkflowFailsClosedOnRowScopeBypass (+1 khác) |
| `schema_fk_expand.go` | prod | 110 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `schema_link.go` | prod | 330 | 8 | types: DateRange; fn: ResolveDateRange, SelectRelevantTables |
| `session.go` | prod | 292 | 13 | types: DimensionSpec, SlotSpec, RowScopeRule; fn: EffectiveOverrides, ScopeKey, NewSQLSessionStore |
| `session_test.go` | test | 390 | 8 | Test: TestMultiTurnBreakdownAndFollowUpSession, TestGenericSlotSpecsRowScopeAndExtraRedaction (+6 khác) |
| `templates.go` | prod | 174 | 8 | types: SQLTemplateParam, SQLReportTemplate, SQLTemplateRegistry; fn: RenderTemplateSQL, NewSQLTemplateRegistry, Save |
| `unit_cost.go` | prod | 35 | 2 | fn: EstimateSQLRequestCostUSD, WithinUnitCostCeiling |
| `workflow.go` | prod | 238 | 5 | types: EntityLookupSpec, EntityCandidate, ClarificationQuestion; fn: PlanSQLWorkflow |
| `workflow_helpers.go` | prod | 230 | 9 | fn: FormatBreakdownSummary |
| `workflow_test.go` | test | 177 | 6 | Test: TestResolveDateRangeDeterministic, TestSelectRelevantTablesFromLargeCatalog (+4 khác) |
| `write_preview.go` | prod | 264 | 9 | types: ParameterizedReadOnlyRunner, WriteTemplateSpec, WritePreview; fn: BuildWritePreview, BuildScopedWritePreview, ValidateApprovedWriteSQL |
| `write_preview_test.go` | test | 67 | 2 | Test: TestValidateApprovedWriteSQLInvariants, TestBuildScopedWritePreviewParameterizedAndRowScoped |

### `execution/toolcalling/` — 2 prod / 2 test · 457 dòng · 18 func
*Điều phối gọi tool có kiểm soát*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `dispatcher.go` | prod | 149 | 6 | types: ToolCallRequest, ToolCallResult, RegisteredTool; fn: NewParallelToolDispatcher, Register, Dispatch |
| `dispatcher_test.go` | test | 105 | 3 | Test: TestParallelToolDispatcherAndSelfCorrectionFeedback, TestDispatcherSingleCallAndCanceledContext (+1 khác) |
| `jsonrepair.go` | prod | 167 | 7 | fn: ExtractBalancedJSON, RepairJSON, RepairAndUnmarshal |
| `jsonrepair_test.go` | test | 36 | 2 | Test: TestRepairAndUnmarshalExtractsMessyJSON, TestRepairJSONStringAwarePreservesLiterals |

### `execution/toolcalling/catalog/` — 1 prod / 1 test · 185 dòng · 9 func
*Danh mục tool sandboxed*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `catalog.go` | prod | 149 | 8 | types: Template, Binding; fn: ValidName, ValidKind, MergeConfig |
| `catalog_test.go` | test | 36 | 1 | Test: TestMergeAndValidateConfig |

### `execution/workflow/` — 3 prod / 1 test · 752 dòng · 27 func
*Runner workflow có checkpoint (chưa nối luồng chính)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `checkpoint.go` | prod | 70 | 4 | types: Checkpoint, InterruptibleResult; fn: ExecuteInterruptible, ResumeFromCheckpoint |
| `graph.go` | prod | 258 | 8 | types: Node, Edge, Graph; fn: ValidateGraph, HasErrors |
| `runner.go` | prod | 295 | 12 | types: StepResult, StepRecord, RunResult; fn: NewRunner, Register, TopoOrder |
| `workflow_test.go` | test | 129 | 3 | Test: TestValidateGraphCatchesCycleChainedAIAndOrphanSideEffect, TestRunnerDiamondJoinOverlaySkipAndCancel (+1 khác) |

### `intelligence/intent/` — 10 prod / 4 test · 3,165 dòng · 155 func
*Phân loại ý định tất định và trích xuất tham số*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `classify.go` | prod | 252 | 11 | fn: Classify |
| `classify_test.go` | test | 462 | 19 | Test: TestFocusClause, TestClauseSpans (+17 khác) |
| `clauses.go` | prod | 236 | 17 | fn: FocusClause |
| `comparison.go` | prod | 118 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `compile.go` | prod | 151 | 11 | fn: Compile, Installed, MetricKeywords |
| `compile_test.go` | test | 271 | 6 | Test: TestDataRouteRequiresCapability, TestUninstalledRouteRejectedOnCompile (+4 khác) |
| `generic.go` | prod | 181 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `match.go` | prod | 196 | 14 | Nội bộ/khai báo hằng hoặc gói |
| `signals.go` | prod | 150 | 14 | fn: ValidSignal |
| `slots.go` | prod | 253 | 13 | Nội bộ/khai báo hằng hoặc gói |
| `slots_test.go` | test | 216 | 6 | Test: TestSingleValueSlotResolution, TestMultipleDistinctSlotValuesRejected (+4 khác) |
| `types.go` | prod | 197 | 7 | types: Def, Unsupported, Options; fn: SetOptions, Any |
| `unsupported.go` | prod | 242 | 16 | fn: UnsupportedCue |
| `why_test.go` | test | 240 | 8 | Test: TestClassifyExplainFullMatchAndPartialMatch, TestClassifySourceCandidateClarify (+6 khác) |

### `intelligence/models/` — 21 prod / 18 test · 6,279 dòng · 215 func
*Cổng LLM vendor-agnostic: chat, SSE stream, tiered, failover, hedged, vision, audio, embed, prompt cache*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `adaptive_router.go` | prod | 110 | 3 | types: BackendScore, AdaptiveLatencyRouter; fn: NewAdaptiveLatencyRouter, Observe, Rank |
| `answer_mode.go` | prod | 55 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `answer_mode_test.go` | test | 123 | 4 | Test: TestDefaultPromptMatchesLegacy, TestPromptConfiguredByPack (+2 khác) |
| `audio.go` | prod | 177 | 5 | types: Audio; fn: NewAudio, Name, Transcribe |
| `audio_test.go` | test | 46 | 1 | Test: TestAudioTranscribeParsesJSON |
| `caller.go` | prod | 176 | 7 | fn: SetEgressTransportWrapper |
| `chat.go` | prod | 233 | 12 | types: Chat, Answerer; fn: NewAnswerer, SetAPIKey, Generate |
| `chat_stream.go` | prod | 135 | 1 | fn: StreamGenerate |
| `chat_test.go` | test | 352 | 8 | Test: TestChatGateway, TestWrapEvidenceBlocks (+6 khác) |
| `decide.go` | prod | 101 | 5 | types: Decide; fn: NewDecider, Choice, Propositions |
| `decide_test.go` | test | 106 | 2 | Test: TestDecide, TestDecideTranTong |
| `embed.go` | prod | 319 | 19 | types: ServiceConfig, Embedder, Reranker; fn: ServiceFromEnv, NewEmbedder, Name |
| `embed_test.go` | test | 287 | 6 | Test: TestEmbeddings, TestRerank (+4 khác) |
| `failover.go` | prod | 197 | 10 | types: ProviderCircuitBreaker, ProviderBackend, FailoverGateway; fn: IsProviderOutage, IsQuickRetryable, NewProviderCircuitBreaker |
| `hedged.go` | prod | 82 | 1 | types: HedgedGateway; fn: Generate |
| `image_gen_harness.go` | prod | 141 | 3 | types: ImageGenRequest, ImageGenSpec; fn: PrepareImageGenSpec, ComposeImageGenPrompt, VerifyGeneratedImage |
| `live_prompt_tokens_test.go` | test | 58 | 2 | Test: TestLivePromptTokensBriefVersusHistory (+1 khác) |
| `messages.go` | prod | 205 | 2 | types: Messages, MessagesTrace; fn: SystemPrompt, Generate |
| `messages_http.go` | prod | 324 | 18 | types: Config; fn: Calls, Reset, LoopbackEndpoint |
| `messages_params_test.go` | test | 397 | 19 | Test: TestMessagesDefaultNoSendSampling, TestMessagesProviderRejectTemperature (+17 khác) |
| `messages_test.go` | test | 135 | 3 | Test: TestMessagesGateway, TestNewFromConfig (+1 khác) |
| `model_config_env_test.go` | test | 118 | 3 | Test: TestServiceFromEnvLoadsAndValidatesModelParams, TestServiceConfigFailClosedOnInvalidEnvParams (+1 khác) |
| `models.go` | prod | 103 | 5 | types: Request, Gateway, Extractive; fn: Generate, Calls, Reset |
| `models_test.go` | test | 248 | 8 | Test: TestExtractive, TestFromConfig (+6 khác) |
| `prompt_cache.go` | prod | 159 | 9 | types: PromptMessage, ModelParamProfile, AdaptedParams; fn: ComposeSystemPrompt, SplitSystemPrompt, StripCacheMarker |
| `prompt_cache_failover_test.go` | test | 130 | 4 | Test: TestPromptCacheSplitBreakpointsAndToolSort, TestFailoverCircuitBreakerAndBYOKStrict (+2 khác) |
| `rewrite.go` | prod | 82 | 4 | types: Turn, RewriteRequest, RewriteResult; fn: NewRewriter, Rewrite |
| `rewrite_test.go` | test | 139 | 5 | Test: TestRewriter, TestRewriterVocabularyHints (+3 khác) |
| `tiered_gateway.go` | prod | 78 | 2 | types: TieredGateway; fn: ShouldUseFast, Generate |
| `tiered_gateway_test.go` | test | 132 | 4 | Test: TestTieredGatewayRoutesSimpleToFastAndComplexToStrong, TestTieredGatewayEscalatesOnFastFailureOrRefusal (+2 khác) |
| `vision.go` | prod | 225 | 6 | types: Vision; fn: NewVision, Name, Extract |
| `vision_fuzz_test.go` | test | 24 | 1 | Test: FuzzInspectRawImageBytesAndRecoverModelJSON |
| `vision_harness_pipeline.go` | prod | 202 | 4 | types: VisionHarnessConfig, ImageQualityReport, VisionHarnessResult; fn: ComposeVisionSystemPrompt, AssessImageQuality, RecoverModelJSON |
| `vision_harness_pipeline_test.go` | test | 84 | 3 | Test: TestAssessImageQualityDetectsBlankAndLazyLoadCutoff, TestRecoverModelJSONAndEvaluateVisionTrace (+1 khác) |
| `vision_preflight.go` | prod | 238 | 10 | types: ImageCodeFacts; fn: InspectImagePreflight, InspectRawImageBytes, PromptBlock |
| `vision_preflight_test.go` | test | 261 | 8 | Test: TestVisionPreflightRejectsCorruptTinyAndBlankBeforeLLM, TestVisionPreflightInjectsCodeFactsAndParsesClosedSchema (+6 khác) |
| `vision_rubric.go` | prod | 165 | 3 | types: ProbeScoreResult, VisionFinding; fn: ScoreVisionProbes, CalibratedVisionScore, ValidateVisionFindings |
| `vision_rubric_test.go` | test | 64 | 2 | Test: TestScoreVisionProbesDeterministicAndTriState, TestValidateVisionFindingsEvidenceFloorAndDedup |
| `vision_test.go` | test | 68 | 1 | Test: TestVisionExtractStructuredJSON |

### `intelligence/rag/` — 17 prod / 23 test · 7,885 dòng · 268 func
*Facade RAG BiTemporal lai (BM25 + vector + RRF + CRAG)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `adaptive.go` | prod | 179 | 5 | types: AdaptiveRetriever; fn: Valid, NewAdaptiveRetriever, Retrieve |
| `adaptive_and_chaos_test.go` | test | 125 | 3 | Test: TestCSVToMarkdownDirtyProductionEdgeCases, TestAdaptiveRetrieverCAGvsRAGRoleAndTenantIsolation (+1 khác) |
| `advanced_rag_test.go` | test | 107 | 3 | Test: TestRRFRoundRobinAutoMergeModalityAndSafetyNet, TestMMRCliffLostInMiddleAndNeighborWindows (+1 khác) |
| `all_formats_chaos_test.go` | test | 143 | 1 | Test: TestAllFormatsNonHappyCaseHardening |
| `bm25.go` | prod | 55 | 3 | types: LexicalScorer, IDFScorer, BM25Scorer; fn: Score, DefaultBM25Scorer, Score |
| `boost_test.go` | test | 71 | 3 | Test: TestNewBoostEngineRejectsInvalidRules, TestBoostEnginePrefersHeadMatch (+1 khác) |
| `calibrator_test.go` | test | 92 | 5 | Test: TestRelativePeakCalibratorNormalizesCompressedScale, TestRelativePeakCalibratorFailClosedBelowMinRawPeak (+3 khác) |
| `chunk_audit.go` | prod | 325 | 11 | types: ChunkDefect, StageScores, ChunkAuditCertificate; fn: AuditDocumentChunks |
| `chunk_floor_test.go` | test | 147 | 8 | Test: TestChunkFloorDisabledKeepsBehavior, TestChunkFloorFiltersWeakChunks (+6 khác) |
| `chunker_fuzz_test.go` | test | 54 | 1 | Test: FuzzInspectDocumentUniversalInvariants |
| `contextualizer.go` | prod | 113 | 3 | types: TextSummarizer, AutoContextualizer; fn: Enrich |
| `diacritics.go` | prod | 153 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `diacritics_test.go` | test | 134 | 3 | Test: TestRestoreDiacriticsOnUnaccentedQuery (+2 khác) |
| `dirty_input_case_studies_test.go` | test | 98 | 1 | Test: TestDirtyDataInputCaseStudiesEndToEnd |
| `document_version_test.go` | test | 524 | 25 | Test: TestRetrieveOnlyEffectiveVersion, TestRetrieveTwoVersionSameDiffLucIsConflict (+23 khác) |
| `enterprise_zero_custom_test.go` | test | 137 | 5 | Test: TestTieredParserAutomaticSidecarEscalation, TestAutoContextualizerZeroTouchAndFallback (+3 khác) |
| `expansion.go` | prod | 296 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `expansion_test.go` | test | 349 | 10 | Test: TestExtendAdjacentChunks, TestExtendAdjacentChunksPreservesRank (+8 khác) |
| `ingest_gate.go` | prod | 128 | 2 | types: IngestDryRunReport; fn: Valid, IngestDryRun |
| `ingest_gate_and_glossary_test.go` | test | 142 | 3 | Test: TestIngestDryRunTrafficLightGate, TestDocumentSummaryContextualRetrieval (+1 khác) |
| `inspector.go` | prod | 196 | 6 | types: ChunkDetail, HistogramBucket, StageScorecard; fn: InspectDocument |
| `inspector_test.go` | test | 174 | 4 | Test: TestInspectDocumentDualViewAndHistogram, TestInspectDocumentEmptyAndCapped (+2 khác) |
| `markdown_loader.go` | prod | 192 | 7 | fn: LoadMarkdown, ParseMarkdownDocument, WithBiTemporalFrontmatter |
| `markdown_loader_test.go` | test | 85 | 3 | Test: TestParseMarkdownDocumentTitleSkipsBlankLinesAfterFrontMatter, TestParseMarkdownDocumentSingleLineKeepsBody (+1 khác) |
| `pdf_text_test.go` | test | 183 | 5 | Test: TestPDFTextJoinsBrokenLines, TestPDFTextPreservesTablesAndHeaders (+3 khác) |
| `pre_llm_invariants_test.go` | test | 163 | 1 | Test: TestPreLLMWorldClassInvariants |
| `quality_gate.go` | prod | 231 | 7 | fn: KeepPublished |
| `quality_gate_test.go` | test | 347 | 19 | Test: TestQualityGateHoldsMissingTableColumns, TestQualityGateHoldsShortTableRow (+17 khác) |
| `rag_test.go` | test | 454 | 15 | Test: TestRetrieveEnforcesTenantAndACL, TestRetrieveDiacriticAndQueryRules (+13 khác) |
| `scoring.go` | prod | 298 | 9 | fn: Retrieve |
| `scoring_test.go` | test | 292 | 11 | Test: TestPathSectionAndGroupList, TestGroupListSplitsAtCharLimit (+9 khác) |
| `section_refs.go` | prod | 183 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `semantic.go` | prod | 337 | 10 | types: Embedder, Reranker, VectorSearcher; fn: EmbedKey, EmbedTexts |
| `semantic_test.go` | test | 379 | 24 | Test: TestHybridFindsSemanticMatch, TestHybridEnforcesScope (+22 khác) |
| `source.go` | prod | 345 | 12 | types: Source, SourceSpec, HeadingRule; fn: Load, FileKinds, LoadSourceSpecs |
| `source_test.go` | test | 133 | 1 | Test: TestKnowledgeSourcesLoad |
| `table_split_test.go` | test | 146 | 6 | Test: TestTableSplitRepeatsHeader, TestTableSplitCoversFullDocument (+4 khác) |
| `tiered_parser.go` | prod | 48 | 1 | types: TieredParser; fn: Parse |
| `types.go` | prod | 154 | 3 | types: Document, MemoryIndex |
| `visibility.go` | prod | 173 | 7 | fn: NewMemoryIndex |

### `intelligence/rag/audit/` — 1 prod / 1 test · 422 dòng · 12 func
*Kiểm định chất lượng chunk và diff ingest*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `audit_test.go` | test | 156 | 5 | Test: TestSanitizeIngestText, TestCleanTabularForEmbedding (+3 khác) |
| `ingest_quality.go` | prod | 266 | 7 | types: SanitizeReport, ChunkQuality, Span; fn: StripZeroWidth, SanitizeIngestText, CleanTabularForEmbedding |

### `intelligence/rag/chunk/` — 3 prod / 1 test · 576 dòng · 21 func
*Tách chunk và lưu trữ sự thật BiTemporal*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `bitemporal.go` | prod | 76 | 4 | types: TemporalFact, TemporalFactStore; fn: ValidAt, NewTemporalFactStore, Supersede |
| `chunk_test.go` | test | 136 | 4 | Test: TestCellsAndTableSeparator, TestParseBodyHeadingsListsAndTables (+2 khác) |
| `chunker.go` | prod | 254 | 9 | types: Item; fn: ParseBody, Cells, ColumnName |
| `chunker_cleanup.go` | prod | 110 | 4 | Nội bộ/khai báo hằng hoặc gói |

### `intelligence/rag/parse/` — 8 prod / 5 test · 1,715 dòng · 57 func
*Chuyển đổi PDF/DOCX/XLSX/PPTX/JSON/URL sang Markdown*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `convert.go` | prod | 172 | 8 | fn: ConvertBytesToMarkdown, ConvertBytesToMarkdownWithPDF, ConvertXLSXBytes |
| `convert_test.go` | test | 144 | 4 | Test: TestConvertBytesToMarkdownFormatsAndSanitization, TestConvertBytesToMarkdownPDFAndGuards (+2 khác) |
| `csv_table.go` | prod | 231 | 7 | fn: CSVToMarkdown, PartitionMarkdownTable |
| `google_url.go` | prod | 41 | 1 | fn: BuildGoogleExportURL |
| `json_doc.go` | prod | 200 | 7 | fn: RejectBinaryText, ParseJSONFile, ParseJSON |
| `json_doc_test.go` | test | 81 | 1 | Test: TestParseJSONModesAndGuards |
| `layout.go` | prod | 98 | 2 | types: LayoutParser, HTTPLayoutParser; fn: ParseLayout |
| `layout_batch.go` | prod | 75 | 2 | types: BatchLayoutParser; fn: ParseLayout |
| `layout_batch_test.go` | test | 104 | 3 | Test: TestBatchLayoutParserSplitsLargeDocumentAndTracksProgress, TestBatchLayoutParserFailClosedGuards (+1 khác) |
| `layout_test.go` | test | 75 | 2 | Test: TestHTTPLayoutParserSuccessAndSanitization, TestHTTPLayoutParserFailClosedGuards |
| `multimodal.go` | prod | 99 | 5 | types: MultimodalBlock; fn: EmbeddingText, AttachContextBuffer |
| `parse_test.go` | test | 197 | 5 | Test: TestBuildGoogleExportURL, TestCSVToMarkdown (+3 khác) |
| `pdf.go` | prod | 198 | 10 | fn: PDFClean, PDFLines |

### `intelligence/rag/retrieve/` — 10 prod / 7 test · 2,275 dòng · 94 func
*RRF, rerank safety net, diversity, cliff filter, cache epoch*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `boost.go` | prod | 135 | 4 | types: BoostRule, BoostEngine; fn: NewBoostEngine, Compute |
| `cache.go` | prod | 294 | 13 | types: RetrievalCache; fn: NewRetrievalCache, CacheScope, CacheKey |
| `cache_epoch.go` | prod | 57 | 6 | types: CacheEpoch; fn: DigestPrompt, Signature, Changed |
| `cache_flight.go` | prod | 56 | 1 | types: RetrievalFlight; fn: Do |
| `cache_flight_test.go` | test | 37 | 1 | Test: TestRetrievalFlightCoalescesStampede |
| `cache_test.go` | test | 108 | 4 | Test: TestRetrievalCacheIsolatesTenantRoleScopeAndAsOf, TestRetrievalCacheTTLEvictionAndTenantInvalidation (+2 khác) |
| `calibrator.go` | prod | 94 | 5 | types: ScoreCalibrator, IdentityCalibrator, RelativePeakCalibrator; fn: Calibrate, Calibrate, Calibrate |
| `crag.go` | prod | 148 | 4 | types: Retriever, QueryRewriter, CorrectiveRetriever; fn: Retrieve |
| `crag_test.go` | test | 95 | 6 | Test: TestCorrectiveRetrieverBlocksSecretEgressToRewriter, TestCorrectiveRetrieverThreeTierAndContextCancel (+4 khác) |
| `diversity_context.go` | prod | 246 | 11 | types: IndexWindow; fn: MMRFilter, CliffDetectFilter, ApplyCharCapAndReorder |
| `diversity_context_test.go` | test | 73 | 2 | Test: TestMMRFilterVectorAndTrigramDiversity, TestApplyCharCapUsesRunesAndLostInMiddleAndWindows |
| `fusion_rrf.go` | prod | 286 | 11 | types: RankedChunk; fn: RRFScore, RRFRoundRobin, ConvexFusion |
| `fusion_rrf_test.go` | test | 61 | 2 | Test: TestRRFRoundRobinAndConvexFusion, TestAutoMergeModalityBoostAndSafetyNet |
| `glossary.go` | prod | 94 | 3 | types: WorkspaceGlossary; fn: NewWorkspaceGlossary, Expand |
| `retrieve_test.go` | test | 124 | 4 | Test: TestBoostEngineValidationAndCompute, TestCacheEpochAndFence (+2 khác) |
| `table_calc.go` | prod | 276 | 13 | types: TableCalcResult; fn: CalculateMarkdownTable |
| `table_calc_test.go` | test | 91 | 4 | Test: TestCalculateMarkdownTableExactDecimalOperations, TestCalculateMarkdownTableHandlesErrors (+2 khác) |

### `intelligence/router/` — 2 prod / 2 test · 915 dòng · 31 func
*Định tuyến tới 8 `RouteKind` tất định*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `router.go` | prod | 297 | 12 | types: Settings, ParentType; fn: Route |
| `router_narrow.go` | prod | 95 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `router_test.go` | test | 286 | 6 | Test: TestAllowsIsFailClosed, TestRouteClarificationReasonDetails (+4 khác) |
| `router_why_test.go` | test | 237 | 7 | Test: TestRouteRecordsChecksInOrder, TestNarrowRecordsBeforeAndAfterCandidates (+5 khác) |

### `internal/cli/` — 8 prod / 3 test · 1,325 dòng · 35 func
*Các lệnh CLI (`serve`, `ingest`, `sync-pack`, `migrate`, `trace`, `verify-release`)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `cli_gaps.go` | prod | 154 | 3 | fn: CmdGaps |
| `cli_trace.go` | prod | 165 | 8 | fn: CmdTrace, CmdTraceDiff, CmdQuarantine |
| `cmd_eval_report.go` | prod | 171 | 4 | fn: CmdEvalReport |
| `cmd_pack_apply.go` | prod | 91 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `cmd_pack_apply_test.go` | test | 50 | 1 | Test: TestCmdPackApplyDryRunAndHTTP |
| `cmd_sync_pack.go` | prod | 49 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `cmd_verify_release.go` | prod | 292 | 5 | fn: CmdVerifyRelease |
| `common.go` | prod | 47 | 3 | fn: NewFlags, CmdMigrate |
| `dispatch.go` | prod | 125 | 4 | fn: Run, RunCtx |
| `dispatch_test.go` | test | 97 | 2 | Test: TestRunValidAndInvalidCommands, TestCmdEvalReportGeneratesHTMLAndJSONAndErrors |
| `verify_release_test.go` | test | 84 | 2 | Test: TestVerifyReleaseCLIGeneratesHTMLJSONAndCertificate, TestVerifyReleaseCLIBlocksOnFailure |

### `internal/gates/` — 0 prod / 5 test · 1,158 dòng · 37 func
*Cổng AST kiến trúc, chống comment slop, tên tiếng Anh, trần 350 dòng/file*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `architecture_test.go` | test | 597 | 22 | Test: TestSharedCodeHasNoTenantLiterals, TestSharedCodeHasNoDomainLiterals (+20 khác) |
| `identity_gate_test.go` | test | 230 | 6 | Test: TestIdentityOnlyEAIS, TestIdentityCatchesLegacyName (+4 khác) |
| `main_test.go` | test | 32 | 1 | Test: TestMain |
| `slop_gate_test.go` | test | 147 | 3 | Test: TestAllPackagesHaveEnglishTestNames, TestNoCommentSlopAndEnglishFilenames (+1 khác) |
| `vendor_gate_test.go` | test | 152 | 5 | Test: TestNoVendorNamesInCode, TestVendorTokenSplitter (+3 khác) |

### `internal/httpapi/` — 54 prod / 60 test · 20,930 dòng · 650 func
*HTTP transport: single route table, middleware, upload streaming, brief, confirm, telemetry, SQL workflow*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `answer_cache.go` | prod | 113 | 5 | fn: Get, Put, InvalidateTenant |
| `answer_cache_test.go` | test | 60 | 1 | Test: TestVerifiedAnswerCacheHonorsS9AndIsolation |
| `answer_model_test.go` | test | 382 | 15 | Test: TestGenerateModelOnByPack, TestGenerateModelErrorThenTrich (+13 khác) |
| `ask_body_limit_test.go` | test | 29 | 3 | Test: TestDecodeAskAcceptsImageBeyondPlainBodyCap, TestDecodeAskRejectsBodyBeyondMediaCap (+1 khác) |
| `audit_metrics.go` | prod | 41 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `auth.go` | prod | 64 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `auth_me_test.go` | test | 58 | 2 | Test: TestAuthMeReturnsRolesCapabilitiesAndMemberships, TestCORSWildcardDoesNotReflectOrigin |
| `block_monitor_test.go` | test | 37 | 1 | Test: TestAuditBlocksListAndVerdict |
| `bootstrap.go` | prod | 97 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `brief_e2e_test.go` | test | 147 | 7 | Test: TestBriefAPIDisabledByDefault, TestBriefPipelineAndAPIEndToEnd (+5 khác) |
| `brief_injection_e2e_test.go` | test | 20 | 1 | Test: TestInjectedQuestionNeverWritesBrief |
| `ci_test.go` | test | 76 | 2 | Test: TestSkipGateScript (+1 khác) |
| `command_http_test.go` | test | 669 | 32 | Test: TestCommandHTTPNotYetXacThuc, TestCommandHTTPTopTuyen (+30 khác) |
| `command_pack_test.go` | test | 191 | 6 | Test: TestPackThatWithToolCommand, TestToolsYamlThresholdIsDemoOnly (+4 khác) |
| `data_version_test.go` | test | 328 | 16 | Test: TestDataVersionDirChangedAfterIngest, TestDataVersionServeOnWrongDir (+14 khác) |
| `db_first_router_test.go` | test | 80 | 4 | Test: TestLoadDBTenantsBootsMultipleTenantsWithoutDiskPack (+3 khác) |
| `decode_json.go` | prod | 72 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `docs_only_pack_test.go` | test | 134 | 6 | Test: TestPackOnlyDocument, TestPackOnlyDocumentSourcesHong (+4 khác) |
| `draft_cache.go` | prod | 144 | 6 | fn: GetOrCompile, Invalidate |
| `draft_cache_test.go` | test | 82 | 2 | Test: TestMergeDraftPackFilesInheritsLiveWhenPartial, TestDraftAppCacheCoalescesAndInvalidates |
| `dryrun_test.go` | test | 947 | 42 | Test: TestDryRunRejectsRunningContainer, TestDryRunRejectsBusyPort (+40 khác) |
| `e2e_test.go` | test | 312 | 7 | Test: TestTraceBenViaKhoiLineAgain, TestCLITrenPG (+5 khác) |
| `eais_hardening_test.go` | test | 78 | 1 | Test: TestEAISHardeningStatusWriterFlushRecoverPanicRateLimitAndMCPGuard |
| `ecosystem_test.go` | test | 71 | 2 | Test: TestResolveSyncDownloadURL, TestOAuthWellKnownDiscovery |
| `enterprise_e2e_http_test.go` | test | 112 | 1 | Test: TestEnterpriseUploadDryRunGlossaryAndFailureFlywheelHTTP |
| `enterprise_value_proof_test.go` | test | 148 | 2 | Test: TestEnterpriseValueProof (+1 khác) |
| `enterprise_workflow_test.go` | test | 60 | 1 | Test: TestBatchReconcileHTTPAdapter |
| `eval_grade_test.go` | test | 41 | 2 | Test: TestEvalGradeEndpointGradesCases, TestEvalGradeRejectsEmptyCases |
| `evidence_log_test.go` | test | 68 | 1 | Test: TestEvidenceLog |
| `evidence_test.go` | test | 102 | 1 | Test: TestEvidenceHTTP |
| `flow_log_test.go` | test | 128 | 3 | Test: TestFlowLogConfigFromEnv, TestFlowLogSilenceParityAndFullTrace (+1 khác) |
| `handlers_agent_keys.go` | prod | 117 | 5 | fn: Authenticate |
| `handlers_agent_keys_scoped.go` | prod | 128 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_agent_sources.go` | prod | 337 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_agents.go` | prod | 314 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_analytics.go` | prod | 294 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_approvals.go` | prod | 254 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_block_monitor.go` | prod | 130 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_brief.go` | prod | 182 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_catalog.go` | prod | 335 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_compliance.go` | prod | 130 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_config.go` | prod | 337 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_config_draft.go` | prod | 349 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_confirm.go` | prod | 108 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_doc_inspect.go` | prod | 90 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_ecosystem.go` | prod | 263 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_eval_grade.go` | prod | 230 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_eval_ops.go` | prod | 177 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_inspector.go` | prod | 278 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_mcp.go` | prod | 127 | 3 | fn: Retrieve |
| `handlers_natural_language_sql.go` | prod | 229 | 5 | fn: GenerateSQL |
| `handlers_ops.go` | prod | 248 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_ops_extended.go` | prod | 264 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_org_admin.go` | prod | 327 | 8 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_query.go` | prod | 311 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_rbac.go` | prod | 267 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_reconcile.go` | prod | 171 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_reconcile_batch.go` | prod | 45 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_sql_connection.go` | prod | 185 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_sql_workflow.go` | prod | 341 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_sso.go` | prod | 344 | 15 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_stream.go` | prod | 101 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_telemetry.go` | prod | 23 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_tenants.go` | prod | 201 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_tool_exec.go` | prod | 339 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_tool_exec_test.go` | test | 85 | 3 | Test: TestSQLGuardBlocksInjectionAndAllowsReadOnlySelect, TestWorkflowDispatcherExecutesAndRepairsJSON (+1 khác) |
| `handlers_upload.go` | prod | 350 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_workflows.go` | prod | 96 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `handlers_workspaces.go` | prod | 313 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `hardening_proof_test.go` | test | 104 | 10 | Test: TestExtractConnectorURLAndSSRFGuard, TestLintGateBlocksSecretLeakBeforePublish (+8 khác) |
| `helpers_test.go` | test | 567 | 33 | Test: TestMain (+32 khác) |
| `hybrid_retrieval_test.go` | test | 288 | 9 | Test: TestRetrievalAgainOnByPack, TestRetrievalAgainEmbedErrorThenIngestBaoError (+7 khác) |
| `ingest_held_docs_test.go` | test | 98 | 3 | Test: TestIngestBaoVersionHeld, TestIngestAgainNoHaVersionAlreadyGateDrop (+1 khác) |
| `inspector_test.go` | test | 173 | 3 | Test: TestInspectorRoutesDisabledInProdMode, TestInspectorUIAndDryRunIngestAndEvidenceValidation (+1 khác) |
| `intent_fallback_test.go` | test | 82 | 3 | Test: TestDuPhongS4TheoPack (+2 khác) |
| `knowledge_gap_test.go` | test | 97 | 1 | Test: TestCorpusGap |
| `mcp_http_test.go` | test | 94 | 1 | Test: TestMCPHTTPEndpointRequiresAuthAndServesTools |
| `metrics_http_test.go` | test | 80 | 1 | Test: TestMetricsHTTPEnforcesRBACAndTenantIsolation |
| `middleware.go` | prod | 338 | 19 | fn: WriteHeader, Write, Flush |
| `pack_thresholds_test.go` | test | 117 | 4 | Test: TestPackThresholdModelMismatchBlocksStartup, TestPackThresholdValues (+2 khác) |
| `prod_readiness_test.go` | test | 112 | 1 | Test: TestProdReadinessConcurrencyMetricsIsolationAndJobPersistence |
| `qa_controls.go` | prod | 9 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `qa_controls_test.go` | test | 24 | 1 | Test: TestQAControlsEnabledOnlyOutsideProd |
| `quota_gate.go` | prod | 90 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `rag_e2e_test.go` | test | 132 | 1 | Test: TestRAGTronUngDung |
| `ratelimit_test.go` | test | 77 | 2 | Test: TestSlidingRateLimiterIsolatesPrincipalsAndReturns429, TestClientIPKeyRespectsTrustedProxiesOnly |
| `rewrite_test.go` | test | 110 | 4 | Test: TestRewriteOnByEachField, TestRewriteViaApp (+2 khác) |
| `room_context.go` | prod | 274 | 11 | types: RoomMessage, RoomContextSnapshot; fn: AppendTurn, Snapshot, Reset |
| `room_context_test.go` | test | 66 | 2 | Test: TestRoomContextWindowAndResetIsolation, TestRoomContextHTTPEndpoints |
| `routes.go` | prod | 185 | 8 | Nội bộ/khai báo hằng hoặc gói |
| `runtime_flow_e2e_test.go` | test | 124 | 2 | Test: TestRuntimeUploadSanitizeAndAskGuardsEndToEnd (+1 khác) |
| `security_audit_test.go` | test | 79 | 3 | Test: TestFullAccessDeniesDelegatedPrincipal, TestAnswerCacheKeyIsolatesScopeAndWorkspace (+1 khác) |
| `security_controls_test.go` | test | 869 | 36 | Test: TestMultiTenantRoutingAndIsolation, TestHITLApprovalsInboxAndFourEyes (+34 khác) |
| `security_wiring_test.go` | test | 40 | 1 | Test: TestSessionRevocationMiddlewareBlocksRevokedSubjectAndKeyVaultRotate |
| `serve.go` | prod | 170 | 2 | types: ServeOptions; fn: Serve |
| `server.go` | prod | 177 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `server_test.go` | test | 945 | 26 | Test: TestServer, TestHealthzKhoHong (+24 khác) |
| `seven_routes_proof_test.go` | test | 40 | 1 | Test: TestAllSevenRoutesAndMcNemarStatisticalGate |
| `sql_persistence.go` | prod | 158 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `sql_scope_test.go` | test | 72 | 1 | Test: TestDelegatedSQLScopeEnforcement |
| `sql_workflow_test.go` | test | 286 | 5 | Test: TestSQLReportTemplatesHTTPRoundTripAndSafety, TestToolSQLValidateEnforcesWritePolicyAndAllowedTables (+3 khác) |
| `sso_e2e_test.go` | test | 266 | 4 | Test: TestAuthTokenDelegationAndRevokeFlow, TestSSOLoginMemberGateExplainAndExportFlow (+2 khác) |
| `store_contracts_test.go` | test | 70 | 1 | Test: TestPGStoreSatisfiesAllHTTPAPIContracts |
| `telemetry_e2e_test.go` | test | 64 | 2 | Test: TestTelemetryEndpointDisabledByDefault, TestTelemetryTaggedAskAndAdminOnlyExport |
| `tenant_bundle_test.go` | test | 17 | 1 | Test: TestBuildJSONTenantBundleLoadsWithMinimalInput |
| `tenant_router.go` | prod | 98 | 5 | fn: Register, ForTenant, TenantIDs |
| `tiered_verify_e2e_test.go` | test | 97 | 1 | Test: TestTieredParserSidecarWithBatchLayoutFeeds5StepGate |
| `trace_secrets_test.go` | test | 240 | 8 | Test: TestServerTraceNoLeakSecretInQueryMultipleClause, TestServerTraceNoLeakValueSecretInProgressNumber (+6 khác) |
| `unit_test.go` | test | 275 | 9 | Test: TestBearerToken, TestCheckListenAddr (+7 khác) |
| `upload_http_test.go` | test | 171 | 2 | Test: TestUploadDocumentConvertsToMarkdownAndTracksJob, TestInjectBiTemporalFrontmatterParsableByRAG |
| `upload_report_view.go` | prod | 15 | 1 | Nội bộ/khai báo hằng hoặc gói |
| `upload_report_view_test.go` | test | 14 | 1 | Test: TestIngestReportViewUsesSnakeCaseKeys |
| `upload_stream.go` | prod | 141 | 3 | fn: Cleanup |
| `upload_stream_test.go` | test | 74 | 2 | Test: TestStreamMultipartUploadHappyAndOversized, TestGlobalUploadSemaphoreRejectsOverflow |

### `internal/runtime/` — 15 prod / 12 test · 3,244 dòng · 134 func
*DI wiring `App`, optional features flags, BYOK decrypt, DB executor*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `app.go` | prod | 262 | 8 | types: Store, Config, App; fn: NewApp, EnableHybrid, HybridThresholds |
| `app_bundle.go` | prod | 303 | 6 | fn: NewAppFromBundle, IngestUploadedDocument |
| `app_bundle_test.go` | test | 64 | 2 | Test: TestApplyBundleOverrides, TestOwnerPromptLeakBaselineAvoidsPublicFalsePositive |
| `app_optional_features.go` | prod | 51 | 3 | Nội bộ/khai báo hằng hoặc gói |
| `app_wiring.go` | prod | 332 | 18 | types: IngestReport; fn: NewConversationHistory, TenantID, TenantDir |
| `byok.go` | prod | 63 | 2 | fn: ResolveTenantBYOKKey |
| `byok_test.go` | test | 46 | 2 | Test: TestResolveTenantBYOKKeyMultiVersionKEK (+1 khác) |
| `dataguard_registry.go` | prod | 45 | 3 | fn: NewDefaultDriverRegistry, BuildBotHarnessFromAgent, ValidateQueryForEngine |
| `dataguard_registry_test.go` | test | 108 | 3 | Test: TestBuildBotHarnessFromAgentHybridCRMAndRelational, TestDefaultDriverRegistryCoversAllThreeEngines (+1 khác) |
| `enterprise_wiring.go` | prod | 281 | 14 | types: EnterpriseRAGConfig; fn: LoadEnterpriseRAGConfig, ApplyTenantRAGOverrides, BuildTieredParser |
| `enterprise_wiring_test.go` | test | 87 | 3 | Test: TestLoadEnterpriseRAGConfigValidationAndWiring, TestOpenFailureRecorderFromEnvCreatesJSONLFile (+1 khác) |
| `flow_config.go` | prod | 52 | 5 | types: FlowLogConfig; fn: ValidTenantID, SanitizeDocStem, EnvBool |
| `keyed_mutex.go` | prod | 60 | 4 | types: KeyedMutex; fn: NewKeyedMutex, Lock, Size |
| `keyed_mutex_test.go` | test | 54 | 1 | Test: TestKeyedMutexSerializesSameKeyAndCleansUp |
| `model_resilience_test.go` | test | 78 | 4 | Test: TestBuildResilientAnswererFailoverAndCircuitBreaker, TestApplyTenantRAGOverrides (+2 khác) |
| `model_wiring.go` | prod | 201 | 12 | types: MeteredModel, UsageAcc, MeteredVision; fn: WithUsage, Generate, Extract |
| `pg_open.go` | prod | 61 | 2 | types: WorldFile; fn: OpenStore, LoadWorld |
| `project_db_executor.go` | prod | 214 | 7 | types: ProjectDBExecutor; fn: NewProjectDBExecutor, DriverRegistry, GenerateSQL |
| `project_db_executor_test.go` | test | 177 | 9 | Test: TestProjectDBExecutorPersistsSQLSession, TestProjectDBExecutorRowScopeAndTemplateExecutionParity (+7 khác) |
| `rag_diversity_temporal_test.go` | test | 71 | 3 | Test: TestDiverseRetrieverDeduplicatesNearIdenticalChunks, TestAutoContextualizerTableCalcAndBiTemporal (+1 khác) |
| `rag_wiring_test.go` | test | 92 | 3 | Test: TestConfigureKnowledgeWiresBM25AndBoostEngine, TestBuildCalibratorSelectsConfiguredStrategy (+1 khác) |
| `tool_executor.go` | prod | 137 | 4 | types: CatalogToolExecutor; fn: NewCatalogToolExecutor, ExecuteTool |
| `tool_executor_test.go` | test | 92 | 3 | Test: TestCatalogToolExecutorGuards (+2 khác) |
| `version.go` | prod | 74 | 4 | fn: BuildRevision, SetBuildVersion |
| `version_test.go` | test | 169 | 6 | Test: TestPickCodeVersion, TestSelfSHA256 (+4 khác) |
| `wiretap.go` | prod | 34 | 2 | fn: DevWireTapEnabled, ConfigureDevWireTap |
| `wiretap_test.go` | test | 36 | 1 | Test: TestDevWireTapDoubleKeyFailClosedGate |

### `internal/testkit/` — 1 prod / 6 test · 4,606 dòng · 205 func
*Helper tải fixture cho test nội bộ*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `pack_contract_test.go` | test | 883 | 34 | Test: TestHoiDauCauDuong, TestChangeCachVietPreservesMeaning (+32 khác) |
| `pipeline_intent_routing_test.go` | test | 1272 | 51 | Test: TestS4NoMatchIntentNotOutOfScope, TestS4ClarifyScopeAndCandidate (+49 khác) |
| `pipeline_rag_and_audit_test.go` | test | 593 | 38 | Test: TestRAGPhienBanTraBanHieuLuc, TestRAGVersionConflict (+36 khác) |
| `pipeline_regression_suite_test.go` | test | 1017 | 51 | Test: TestQueryConfirmIsDanhNumberNotNumberManualTwo, TestClarifyNumberNoAdjacentCandidateEntity (+49 khác) |
| `pipeline_verdict_gate_test.go` | test | 496 | 12 | Test: TestQueryProbeConfirmNoPhanQuyetInvalid, TestGatePhanQuyetCumIsLamLostPhanQuyet (+10 khác) |
| `testkit.go` | prod | 50 | 8 | fn: RootDir, PackDir, SeedEntitiesPath |
| `trace_scope_suite_test.go` | test | 295 | 11 | Test: TestTraceNoLeakEntityOutOfScope, TestTraceKeepsKeyUserFromGoEmbedMaskName (+9 khác) |

### `internal/testkit/kb/` — 0 prod / 2 test · 373 dòng · 11 func
*Fixture tri thức mẫu*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `knowledge_base_test.go` | test | 162 | 6 | Test: TestCorpusKnowledgeDuplicateCompute, TestCorpusKnowledgeDuplicateComputeViaPG (+4 khác) |
| `malformed_probe_test.go` | test | 211 | 5 | Test: TestThamDoKieuHongRAG (+4 khác) |

### `internal/testkit/parity/` — 0 prod / 1 test · 121 dòng · 4 func
*Kiểm thử parity giữa các mode*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `cross_format_parity_test.go` | test | 121 | 4 | Test: TestCrossFormatParityAcrossAllTenDocumentTypes (+3 khác) |

### `internal/testkit/sme/` — 0 prod / 1 test · 92 dòng · 4 func
*Fixture nghiệp vụ SME*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `sme_test.go` | test | 92 | 4 | Test: TestIngestDataSME, TestLuongHoiSME (+2 khác) |

### `internal/testkit/win/gen/` — 7 prod / 1 test · 1,900 dòng · 70 func
*Bộ sinh dữ liệu benchmark Win*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `base.go` | prod | 139 | 4 | Nội bộ/khai báo hằng hoặc gói |
| `files.go` | prod | 190 | 13 | Nội bộ/khai báo hằng hoặc gói |
| `generate.go` | prod | 59 | 1 | fn: Generate |
| `generate_test.go` | test | 831 | 26 | Test: TestDeterministic, TestManifestCoversEveryRecordBothWays (+24 khác) |
| `manifest.go` | prod | 39 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `tenant.go` | prod | 272 | 9 | Nội bộ/khai báo hằng hoặc gói |
| `variants.go` | prod | 148 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `world.go` | prod | 222 | 10 | Nội bộ/khai báo hằng hoặc gói |

### `internal/testkit/win/winrun/` — 3 prod / 4 test · 1,302 dòng · 39 func
*Trình chạy benchmark Win*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `baseline_check.go` | prod | 86 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `baseline_check_internal_test.go` | test | 117 | 2 | Test: TestCheckG1OnAllowedLech, TestCheckG1NumberWithUocQuantity |
| `canary.go` | prod | 294 | 14 | types: CoTenant, CanaryResult; fn: Facts, Entities, Retrieve |
| `canary_internal_test.go` | test | 226 | 9 | Test: TestCanaryTwoTenantSachAndPreservesQueryAnswer, TestCanaryChangeSharedDuong (+7 khác) |
| `variants_internal_test.go` | test | 51 | 1 | Test: TestCheckVariantsOnAllowedLech |
| `winrun.go` | prod | 268 | 5 | types: Config, Result; fn: ModelCalls, ResetModelCalls, Ask |
| `winrun_test.go` | test | 260 | 6 | Test: TestWinRatchet, TestWinTrenPG (+4 khác) |

### `observability/metrics/` — 2 prod / 1 test · 269 dòng · 11 func
*Thống kê độ trễ P50/P95 theo tenant (bounded registry) & Prometheus*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `aggregator.go` | prod | 168 | 7 | types: Snapshot, Aggregator, TenantRegistry; fn: NewAggregator, Record, Snapshot |
| `metrics_test.go` | test | 64 | 3 | Test: TestAggregatorPercentilesAndErrorRate, TestAggregatorRingBufferAndConcurrency (+1 khác) |
| `prometheus.go` | prod | 37 | 1 | fn: FormatPrometheus |

### `observability/traces/` — 16 prod / 18 test · 6,844 dòng · 297 func
*Chuỗi kiểm toán SHA-256, deep redaction, block monitor, diagnostic hints, trace record*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `audit_chain.go` | prod | 193 | 9 | types: AuditChainRow, AuditChainMismatch, AuditChainStore; fn: ComputeAuditRowHash, VerifyAuditChain, VerifyAuditChainFrom |
| `block_monitor.go` | prod | 211 | 6 | types: BlockEvent, BlockMonitorSnapshot, BlockMonitor; fn: ClassifyBlockHeuristic, NewBlockMonitor, Record |
| `block_monitor_persist.go` | prod | 78 | 4 | fn: NewPersistentBlockMonitor |
| `block_monitor_test.go` | test | 53 | 2 | Test: TestBlockMonitorClassifiesAndTracksVerdicts, TestPersistentBlockMonitorSurvivesRestart |
| `build_exec_steps.go` | prod | 170 | 10 | Nội bộ/khai báo hằng hoặc gói |
| `build_steps.go` | prod | 201 | 11 | fn: BuildSteps |
| `decision.go` | prod | 161 | 10 | types: Decision, Notes, Why; fn: Recorded, Reason, Reject |
| `decision_test.go` | test | 129 | 4 | Test: TestDiffEachStage, TestWhyCompact_MergesDuplicateLinesAndTrimsList (+2 khác) |
| `failure_flywheel.go` | prod | 85 | 2 | types: FailureRecord, FailureRecorder; fn: NewFailureRecorder, RecordFromResponse |
| `failure_flywheel_test.go` | test | 68 | 1 | Test: TestFailureRecorderDLPScrubbingFilteringAndConcurrency |
| `flow_logger.go` | prod | 150 | 17 | types: FlowLogger, NoopFlowLogger, DevFlowLogger; fn: Enabled, StageStart, StageEnd |
| `flow_logger_test.go` | test | 85 | 3 | Test: TestDevFlowLoggerRedactsSecretsTruncatesAndConcurrency, TestNoopFlowLoggerContextFallback (+1 khác) |
| `hints.go` | prod | 136 | 6 | types: DiagnosticHint, TurnSummary; fn: ComputeHints |
| `hints_test.go` | test | 26 | 1 | Test: TestComputeHintsOrderingAndCap |
| `record.go` | prod | 125 | 6 | types: Record, Versions, FirstDiff; fn: NewRecord, NewErrorRecord, Validate |
| `record_test.go` | test | 109 | 3 | Test: TestFirstDifferentStep, TestFirstDifferentStep_ErrorTurn (+1 khác) |
| `redact.go` | prod | 265 | 9 | fn: IsSensitiveTraceKey, PrecutWhitespace, RedactValueSecrets |
| `redact_test.go` | test | 140 | 3 | Test: TestTraceRedactorPrecutJSONInStringAndBudget, TestPrecutWhitespaceUTF8AndNestedJSONDepth (+1 khác) |
| `render.go` | prod | 107 | 3 | fn: FormatTable |
| `render_test.go` | test | 178 | 9 | Test: TestFormatTable_HappyTurn, TestFormatTable_DeviantStep (+7 khác) |
| `sanitize.go` | prod | 246 | 7 | fn: Sanitize, SanitizeError, SanitizeRecord |
| `sanitize_test.go` | test | 504 | 21 | Test: TestSanitize_MasksSecrets, TestSanitize_NoFalseMasks (+19 khác) |
| `step.go` | prod | 139 | 4 | types: EvidenceRef, Step, Turn; fn: IsNotRecorded, ValidStage, SpanStage |
| `step_test.go` | test | 326 | 13 | Test: TestBuildSteps_ElevenStages, TestBuildSteps_Timing (+11 khác) |
| `steps_real_test.go` | test | 395 | 12 | Test: TestStepsFromRealTurn, TestCompareTwoRealTurns (+10 khác) |
| `trace.go` | prod | 71 | 6 | types: Span, Trace; fn: New, Do, Spans |
| `trace_chat_test.go` | test | 264 | 13 | Test: TestTraceFull_ChatMultiClauseQuery, TestTraceFull_ChatConfirmFalse (+11 khác) |
| `trace_grounding_test.go` | test | 437 | 23 | Test: TestTraceFull_NoEmptyFieldsAcrossAllSteps, TestTraceFull_S2RuleSpansAndAmbiguousTerms (+21 khác) |
| `trace_row_lock_test.go` | test | 281 | 8 | Test: TestTraceFull_RowLockVerdictGateEveryDimension, TestTraceFull_RowLockQueryOverridesRoute (+6 khác) |
| `trace_security_test.go` | test | 758 | 37 | Test: TestTraceFull_DoubleQuotedSecretMasked, TestTraceFull_QuestionClauseQuotedVerbatim (+35 khác) |
| `trace_stages_test.go` | test | 458 | 24 | Test: TestTraceS8ExportDraftRouteMetrics, TestTraceS8ExportDraftRouteTemplate (+22 khác) |
| `trace_test.go` | test | 52 | 4 | Test: TestMeasure_RecordsStageWithoutSwallowingError, TestUnaccountedExposesTimingGap (+2 khác) |
| `wiretap.go` | prod | 171 | 5 | types: WireTapConfig, WireTapRecord, WireTapTransport; fn: NewWireTapTransport, RoundTrip |
| `wiretap_test.go` | test | 72 | 1 | Test: TestWireTapTransportCapturesAndRedactsSecrets |

### `platform/httpsec/` — 2 prod / 1 test · 372 dòng · 19 func
*Security headers, sliding rate limit, CORS*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `headers.go` | prod | 77 | 3 | fn: ParseAllowedOrigins, SecurityHeaders, ParseStrictACL |
| `httpsec_test.go` | test | 105 | 5 | Test: TestSecurityHeadersAndCORS, TestParseStrictACL (+3 khác) |
| `ratelimit.go` | prod | 190 | 11 | types: SlidingRateLimiter; fn: NewSlidingRateLimiter, SetClock, HasKey |

### `platform/keyvault/` — 2 prod / 3 test · 492 dòng · 16 func
*Mã hóa BYOK AES-256-GCM multi-version KEK (`v1/v2`)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `envelope.go` | prod | 213 | 9 | types: KeyRing; fn: NewKeyRing, BuildAAD, Encrypt |
| `envelope_test.go` | test | 70 | 2 | Test: TestKeyRingEncryptDecryptMultiVersionAndAAD, TestFingerprintAndErrorClassifier |
| `keyvault_hardening_test.go` | test | 123 | 2 | Test: TestKeyVaultHardeningNilPrecompiledAEADSanitizeAndConcurrency (+1 khác) |
| `rotate.go` | prod | 44 | 2 | fn: ReEncrypt, CiphertextVersion |
| `rotate_test.go` | test | 42 | 1 | Test: TestKeyRingReEncryptRotatesMasterKeyZeroDowntime |

### `platform/multidb/` — 2 prod / 1 test · 367 dòng · 21 func
*Tiện ích multi-DB*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `executors_test.go` | test | 163 | 15 | Test: TestMySQLAndMongoExecutorsHappyCaseAndWriteGuard (+14 khác) |
| `mongo_executor.go` | prod | 69 | 2 | types: MongoPipelineRunner, MongoReadOnlyExecutor; fn: Explain, QueryReadOnly |
| `mysql_executor.go` | prod | 135 | 4 | types: SQLReadOnlyExecutor; fn: Explain, QueryReadOnly |

### `platform/pgstore/` — 50 prod / 25 test · 15,501 dòng · 494 func
*Adapter PostgreSQL 17 `FORCE RLS` (brief, confirm token, approvals, vectors, audit, ingest jobs)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `agent_harness.go` | prod | 174 | 5 | types: AgentHarnessConfig |
| `agent_harness_test.go` | test | 40 | 1 | Test: TestNormalizeHarnessConfigSupportsMultiDBAndGenericSchema |
| `agent_keys_store.go` | prod | 341 | 8 | types: AgentKeyMeta, CreatedAgentKey; fn: CreateAgentKey, ListAgentKeys, RevokeAgentKey |
| `agent_store.go` | prod | 234 | 4 | types: AgentRow; fn: ListVisibleAgents, GetAgent, UpsertAgent |
| `analytics_store.go` | prod | 350 | 5 | types: BotOverviewRow, StageLatencyBreakdown, BotRequestRow; fn: GetBotOverview, GetBotDetailAnalytics |
| `analytics_timeline.go` | prod | 237 | 3 | types: HourlyBucket, BotHourlyTimeline, KnowledgeGapRow; fn: GetBotHourlyTimeline, GetKnowledgeGaps, GetQuotaStatus |
| `async_jobs.go` | prod | 137 | 4 | types: AsyncJob; fn: EnqueueAsyncJob, ClaimNextAsyncJob, CompleteAsyncJob |
| `auth_store.go` | prod | 230 | 14 | fn: TablePrefix, SetTablePrefix, LookupMember |
| `block_events.go` | prod | 168 | 4 | fn: UpsertBlockEvent, SetBlockEventVerdict, BlockEventsSnapshot |
| `brief_confirm_store.go` | prod | 176 | 10 | fn: BriefStore, ConfirmTokenStore, Update |
| `brief_confirm_store_test.go` | test | 149 | 5 | Test: TestBriefStoreRoundTripAndTenantIsolation, TestBriefStoreConcurrentUpdatesDoNotLoseWrites (+3 khác) |
| `config_draft_store.go` | prod | 58 | 2 | types: ConfigDraftRecord; fn: GetConfigDraft, DiscardConfigDraft |
| `config_sync_store.go` | prod | 211 | 5 | fn: ListActiveTenants, LatestConfigVersion, SyncPackBundle |
| `consent_store.go` | prod | 87 | 2 | types: ConsentRecord; fn: ListConsents, RecordConsent |
| `datasource_store.go` | prod | 233 | 5 | types: DataSourceRow; fn: ListAgentDataSources, GetAgentDataSourceSecret, UpsertAgentDataSource |
| `delete_by_tenant_test.go` | test | 127 | 2 | Test: TestDeleteOnlyLineOfTenantWhenExceedRLS, TestEmbedOnlyDeleteVectorOfTenantWhenExceedRLS |
| `document_store_test.go` | test | 169 | 4 | Test: TestDocumentVersionIngestPG, TestMigration0007NangLevelAndReady (+2 khác) |
| `documents_list.go` | prod | 157 | 5 | types: DocumentSummary, VectorSpaceStats; fn: ListDocuments, DeleteDocument, UpsertDocument |
| `embed_draft_test.go` | test | 65 | 2 | Test: TestEmbedNoSendDraftPG (+1 khác) |
| `env.go` | prod | 16 | 2 | fn: EnvDSN |
| `generic_metadata_source.go` | prod | 212 | 8 | types: GenericMetadataMapping, PostgresGenericMetadataSource; fn: DefaultGenericMetadataMapping, LoadGenericMetadata |
| `governance_store.go` | prod | 274 | 8 | types: PGApprovalStore, PGAuditChainStore; fn: NewPGApprovalStore, Submit, List |
| `history_store.go` | prod | 132 | 8 | types: PGConversationHistory; fn: NewPGConversationHistory, Append, Recent |
| `history_store_test.go` | test | 229 | 5 | Test: TestPGConversationHistoryValidation, TestPGConversationHistoryAppendRecentOrderAndTenantIsolation (+3 khác) |
| `ingest_ledger_test.go` | test | 472 | 14 | Test: TestLoadRecordsWriteAndReplay, TestLoadRecordsNotYetIngestAndIngestNoVersion (+12 khác) |
| `job_store_adapter.go` | prod | 97 | 3 | types: PGJobStore; fn: NewPGJobStore, Save, LoadAll |
| `knowledge_sql.go` | prod | 167 | 5 | fn: KnowledgeSQL |
| `knowledge_sql_test.go` | test | 98 | 1 | Test: TestSourceKnowledgePostgres |
| `load.go` | prod | 213 | 11 | types: LoadInfo, LoadRecord; fn: Load, LoadWithVersion, LoadWithQuarantine |
| `members_byok_store.go` | prod | 248 | 7 | types: TenantMemberRow, BYOKKeyMeta; fn: ListTenantMembers, UpsertTenantMember, DeleteTenantMember |
| `migrate.go` | prod | 115 | 2 | fn: Migrate |
| `migrate_test.go` | test | 254 | 4 | Test: TestMigrateDongThoiTrenDBTrong, TestMigrateDanhComputeTableChecksum (+2 khác) |
| `ops_store.go` | prod | 335 | 10 | types: IngestJobRecord; fn: SaveIngestJob, FailStaleIngestJobs, GetIngestJob |
| `partial_embed_test.go` | test | 67 | 2 | Test: TestEmbedWriteTungPhanPG (+1 khác) |
| `pgerr.go` | prod | 43 | 2 | fn: SQLState |
| `pgerr_test.go` | test | 124 | 2 | Test: TestPhanKindErrorPG, TestErrorPGThatViaPrintTenant |
| `pgreport_store.go` | prod | 195 | 9 | types: PGReportStore; fn: NewPGReportStore, SetHook, ClassifyReportPG |
| `pgreport_tx.go` | prod | 211 | 14 | fn: Lock, GetRecord, SlotRecords |
| `pgstore.go` | prod | 273 | 10 | types: Store; fn: Open, Close, Setting |
| `pgstore_test.go` | test | 431 | 12 | Test: TestGUCGetFromNguCanh, TestOpenRejectRoleExceedRLS (+10 khác) |
| `pgticket_contract_test.go` | test | 688 | 22 | Test: TestU1BoundaryCommit (+21 khác) |
| `pgticket_env_test.go` | test | 201 | 13 | Helper/fixture cho kiểm thử |
| `pgticket_store.go` | prod | 307 | 16 | types: TenantTxBeginner, PGTicketStore; fn: NewPGTicketStore, FindLedger, FindOpenTicket |
| `pgticket_test.go` | test | 1024 | 31 | Test: TestPGTicketReplayValidTungField, TestPGTicketReplayNumberAmAndFieldEmpty (+29 khác) |
| `pgvector_backend.go` | prod | 249 | 12 | types: VectorHit, PgVectorBackend; fn: SchemaSQL, FormatVectorLiteralChecked, FormatVectorLiteral |
| `pgvector_backend_test.go` | test | 61 | 2 | Test: TestPgVectorLiteralRoundTripAndValidation, TestPgVectorBackendValidatesTableAndNonFiniteVectors |
| `pgvector_bench_test.go` | test | 31 | 2 | Helper/fixture cho kiểm thử |
| `ratelimit_store.go` | prod | 49 | 1 | fn: IncrementWindow |
| `rbac_store.go` | prod | 267 | 7 | types: OrgUnitRow, ResourceShareRow; fn: ListOrgUnits, UpsertOrgUnit, DeleteOrgUnit |
| `readonly_pool.go` | prod | 253 | 8 | types: ReadOnlySQLRunner; fn: ValidateExplainPlanJSON, ExplainReadOnly, QueryReadOnly |
| `ready.go` | prod | 246 | 6 | fn: Ping, Ready |
| `ready_test.go` | test | 117 | 3 | Test: TestReadyKhoSanSang, TestReadyLineWhenRLSOff (+1 khác) |
| `ready_ticket_test.go` | test | 112 | 1 | Test: TestReadyThreeTableTicket |
| `reports_read_store.go` | prod | 267 | 5 | types: ReportRecordView, DiscrepancyTicketView, ReportRecordsResponse; fn: ListReportRecords, ListDiscrepancyTickets, ResolveDiscrepancyTicket |
| `risk_audit_store.go` | prod | 121 | 1 | types: FlaggedDecisionRow, RiskSummary; fn: RiskAuditSummary |
| `room_contexts.go` | prod | 149 | 4 | types: RoomMessageRow, RoomContextRow; fn: AppendRoomTurn, GetRoomContext, ResetRoomContext |
| `schema_introspect.go` | prod | 289 | 11 | fn: TestReadOnlyDSN, IntrospectSchemaFromDSN, IntrospectSchemaFromEnv |
| `schema_introspect_test.go` | test | 101 | 3 | Test: TestIntrospectSchemaRejectsInvalidEnvNameAndSuperuser, TestIntrospectSchemaAndReadOnlyRunnerLivePG (+1 khác) |
| `session_revocation.go` | prod | 69 | 2 | fn: RevokeSubjectSessions, SubjectRevokedBefore |
| `sql_store.go` | prod | 251 | 10 | fn: SaveSQLPack, SaveSQLPackWithTemplates, GetSQLPack |
| `tenant_rag.go` | prod | 99 | 4 | types: TenantRAGConfig; fn: SetTenantSemantic, SetTenantKnowledge, TenantRAG |
| `tenant_sync.go` | prod | 72 | 3 | fn: NotifyTenantInvalidate, WatchTenantInvalidations, WithTenantAdvisoryLock |
| `tenanttx.go` | prod | 24 | 1 | fn: BeginTenantTx |
| `tenanttx_test.go` | test | 154 | 6 | Test: TestBeginTenantTxDatGUCAndNoRoSangGiaoDichAfter, TestBeginTenantTxRejectWhenMissingTenant (+4 khác) |
| `tool_catalog_store.go` | prod | 190 | 7 | fn: ListToolTemplates, GetToolTemplate, UpsertToolTemplate |
| `trace_store.go` | prod | 286 | 10 | types: QuarantineRecord, UsageRecord; fn: SaveDecision, Decision, SaveQuarantine |
| `trace_store_test.go` | test | 879 | 27 | Test: TestTraceForPhep, TestTraceRejectTenantDifferent (+25 khác) |
| `vector.go` | prod | 93 | 2 | fn: EmbedKnowledge, PruneVectorSpaces |
| `vector_backend.go` | prod | 94 | 7 | types: VectorRecord, VectorBackend, ArrayVectorBackend; fn: Mark, ExistingHashes, Load |
| `vector_backend_test.go` | test | 59 | 8 | Test: TestStoreVectorBackendDefaultsAndAllowsOCPOverride, TestEmbedKnowledgeAndPruneFailClosedValidation (+6 khác) |
| `vector_cleanup_test.go` | test | 108 | 2 | Test: TestSingleVectorNoGianLegacy, TestDonVectorVaiVuotRLSChiTenantMinh |
| `vector_test.go` | test | 281 | 8 | Test: TestVectorKnowledgePG, TestTablePrefixValidation (+6 khác) |
| `workflow_store.go` | prod | 253 | 9 | types: WorkflowRun, ModelPricing; fn: Valid, SaveWorkflowRun, GetWorkflowRunByApproval |
| `workspace_member_store.go` | prod | 218 | 5 | types: WorkspaceMemberRow; fn: ListWorkspaceMembers, UpsertWorkspaceMember, DeleteWorkspaceMember |
| `workspace_store.go` | prod | 290 | 6 | types: WorkspaceRow; fn: LookupMemberOrgPath, ListVisibleWorkspaces, UpsertWorkspace |

### `platform/safenet/` — 5 prod / 2 test · 673 dòng · 28 func
*Chống SSRF lúc connect, private DB DSN guard, IP allowlist, two-tier limiter*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `guard_ratelimit_test.go` | test | 66 | 2 | Test: TestIPAllowlistCIDRAndDDNSStaleCache, TestTwoTierLimiterBlocksRandomKeyScan |
| `ipallowlist.go` | prod | 100 | 4 | types: IPAllowlist; fn: NewIPAllowlist, Refresh, Allow |
| `ipguard.go` | prod | 118 | 4 | fn: IsPrivateAddr, IsBlockedHost, ValidatePublicURL |
| `ratelimit.go` | prod | 92 | 4 | types: FixedWindowCounter, TwoTierLimiter; fn: NewFixedWindowCounter, Hit, NewTwoTierLimiter |
| `ratelimit_store.go` | prod | 53 | 4 | types: WindowCounterStore, MemoryWindowStore, DistributedTwoTierLimiter; fn: NewMemoryWindowStore, IncrementWindow, NewDistributedTwoTierLimiter |
| `safenet_test.go` | test | 130 | 5 | Test: TestIsPrivateAddrBlocksAllInternalRanges, TestValidatePublicURL (+3 khác) |
| `transport.go` | prod | 114 | 5 | types: Options; fn: NewTransport, RoundTrip, NewClient |

### `reliability/grader/` — 4 prod / 2 test · 1,193 dòng · 28 func
*Chấm điểm 5 bước pipeline*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `answer_grader.go` | prod | 183 | 4 | types: TraceStepSummary, AnswerGradeInput, GradeDimension; fn: GradeAnswer |
| `answer_grader_dims.go` | prod | 258 | 6 | Nội bộ/khai báo hằng hoặc gói |
| `answer_grader_test.go` | test | 81 | 3 | Test: TestGradeAnswerHealthyResolved, TestGradeAnswerAttributesPreLLMVsLLM (+1 khác) |
| `step_checks.go` | prod | 249 | 5 | fn: VerifyParseStep, VerifyChunkStep, VerifyEmbedStep |
| `step_verifier.go` | prod | 276 | 8 | types: StepCheck, StepVerification, PipelineVerificationReport; fn: VerifyPipeline, SignPipelineReport, VerifyPipelineCertificate |
| `step_verifier_test.go` | test | 146 | 2 | Test: TestVerifyPipelineAllFiveStepsPassAndCertificate, TestVerifyPipelineFailureModesAndEdgeCases |

### `reliability/guard/` — 7 prod / 5 test · 1,184 dòng · 49 func
*Two-Stage DLP (Luhn + entropy), prompt injection, prompt leak, tool output guard (kèm rolemask)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `dlp.go` | prod | 146 | 5 | types: DLPRule, DLPGuard; fn: NewDLPGuard, HasPII, Scrub |
| `dlp_fuzz_test.go` | test | 39 | 1 | Test: FuzzDLPScrubIdempotenceAndSecretMask |
| `dlp_test.go` | test | 74 | 4 | Test: TestNewDLPGuardValidation, TestDLPGuardVNStandardAndCustomRules (+2 khác) |
| `moderation.go` | prod | 89 | 4 | types: ModerationPolicy, ModerationResult; fn: DefaultModerationPolicy, DecideModeration |
| `moderation_test.go` | test | 26 | 1 | Test: TestDecideModerationThresholdsAndOverrides |
| `prompt_injection.go` | prod | 26 | 1 | fn: IsPromptInjection |
| `prompt_leak.go` | prod | 302 | 12 | types: LeakVerdict, LeakBaseline; fn: NewCanary, CanaryInstruction, DefensiveReminder |
| `prompt_leak_test.go` | test | 146 | 5 | Test: TestStripReasoningBasicAndOrphanClose, TestStreamingReasoningStripper (+3 khác) |
| `prompt_leak_values.go` | prod | 97 | 5 | Nội bộ/khai báo hằng hoặc gói |
| `reasoning_strip.go` | prod | 150 | 7 | types: StreamingReasoningStripper; fn: StripReasoning, Write, Flush |
| `tool_output.go` | prod | 43 | 1 | types: ToolOutputCheck; fn: InspectToolOutput |
| `tool_output_test.go` | test | 46 | 3 | Test: TestInspectToolOutputBlocksIndirectPromptInjection, TestInspectToolOutputScrubsDLP (+1 khác) |

### `reliability/rolemask/` — 1 prod / 1 test · 198 dòng · 15 func
*Che SĐT VN theo vai trong văn bản tự do (GoFind sync, 0 regexp, fuzz 26M execs)*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `rolemask.go` | prod | 116 | 9 | fn: CanSeeFull, Mask, MaskForRole |
| `rolemask_test.go` | test | 82 | 6 | Test: TestMaskFormats, TestNoFalsePositives (+4 khác) |

### `reliability/validation/` — 10 prod / 6 test · 3,338 dòng · 150 func
*Hậu kiểm S9: số học `*big.Rat`, cross-row check, typed claims*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `binding.go` | prod | 148 | 3 | fn: CountNumbers, BindClaims |
| `binding_test.go` | test | 180 | 9 | Test: TestBindClaims_NoFalseBlocks, TestBindClaims_OneWayMismatchRejected (+7 khác) |
| `kinds.go` | prod | 209 | 12 | types: NumberKind, AskedNumber; fn: TypedFidelity, AskedNumbers |
| `kinds_calc.go` | prod | 275 | 11 | fn: RoundsTo |
| `kinds_context.go` | prod | 99 | 7 | fn: PercentCell |
| `knowledge.go` | prod | 304 | 20 | fn: Dimensions, ForbidUnitWords, Bound |
| `knowledge_test.go` | test | 397 | 20 | Test: TestDimensions, TestForbidDimensions (+18 khác) |
| `number_kinds_test.go` | test | 472 | 12 | Test: TestNumberKindsPositive, TestNumberKindsNegative (+10 khác) |
| `numeric.go` | prod | 159 | 8 | fn: Fidelity |
| `numeric_test.go` | test | 129 | 9 | Test: TestFidelityIgnore_DoesNotTrimMidNumber, TestFidelityIgnore_DoesNotTurnUnverifiedIntoVerifiedNumber (+7 khác) |
| `output_fidelity.go` | prod | 183 | 6 | types: DegenerationResult, CritiqueResult, CrossRowMismatch; fn: DetectDegeneration, ParseCritiqueTokens, ShouldRefuseCritique |
| `subject.go` | prod | 74 | 4 | fn: Subjects |
| `table_binding.go` | prod | 220 | 11 | fn: TableRowBinding |
| `table_binding_test.go` | test | 34 | 1 | Test: TestTableRowBindingDetectsCrossRowPriceSwap |
| `typed_claims.go` | prod | 235 | 9 | fn: TypedClaims, HasNumber, AsksNumber |
| `typed_claims_test.go` | test | 220 | 8 | Test: TestTypedClaims_PositiveCases, TestTypedClaims_NegativeCases (+6 khác) |

### `scripts/gates/bodydiff/` — 1 prod / 1 test · 366 dòng · 18 func
*Tool so sánh diff body trong cổng kiểm*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `main.go` | prod | 246 | 7 | Nội bộ/khai báo hằng hoặc gói |
| `main_test.go` | test | 120 | 11 | Test: TestGiu, TestDao (+9 khác) |

### `simulations/fixtures/` — 1 prod / 0 test · 144 dòng · 4 func
*Loader fixture cho mô phỏng*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `fixtures.go` | prod | 144 | 4 | fn: LoadDirectory, LoadFacts |

### `tools/sso-portal/` — 3 prod / 1 test · 834 dòng · 27 func
*Cổng SSO PKCE cục bộ phục vụ dev/demo*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `login_page.go` | prod | 134 | 2 | Nội bộ/khai báo hằng hoặc gói |
| `main.go` | prod | 316 | 11 | Nội bộ/khai báo hằng hoặc gói |
| `main_test.go` | test | 196 | 5 | Test: TestPKCERoundTripAndReplayProtection, TestAuthorizeRejectsDisallowedOriginAndBadPassword (+3 khác) |
| `store.go` | prod | 188 | 9 | types: UserAccount |

### `ui/inspector/` — 1 prod / 1 test · 24 dòng · 1 func
*Asset UI inspector nhúng sẵn*

| Tệp | Loại | Dòng | Func | Tóm tắt nội dung |
| :--- | :---: | :---: | :---: | :--- |
| `embed.go` | prod | 9 | 0 | Nội bộ/khai báo hằng hoặc gói |
| `embed_test.go` | test | 15 | 1 | Test: TestEmbeddedInspectorAssetsValid |
