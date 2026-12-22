# Progressive Disclosure — Implementation Blueprints & Bootstrap Prompt

Load this reference when building a specific data-input pipeline or bootstrapping another project/server.

## 1. 5-Domain Implementation Blueprint

| Domain | Layer 1: Always-On Index | Layer 2: On-Demand Scope | Layer 3: Execution & Hard Brakes |
|---|---|---|---|
| **Document / RAG** | **DocCard:** `title`, `summary` (~160 chars), `word_count`, `brief` (`<500` words), `outline` (heading tree + line numbers) | **Breadcrumb Chunking:** `[Doc Title › Chapter › Section]` prepended to natural heading/paragraph chunks | Expand adjacent chunks (`id-1`/`id+1`) or whole table on demand; max 1 routing level |
| **Text-to-SQL Harness** | **DB Overview:** 1 line/table (`table: desc (cols:N; fk->...)`, ~15–25 tok/table) | **Hybrid Schema Retrieval + Slim DDL:** Top-K seed tables, max `5` enum samples/col, explicit `JOIN_HINTS`, hard char budget (`~3.5K` tok) | **FK Bridge BFS** (`max_hops=2`, blacklist `audit_logs`/`sessions`/`migrations`), AST read-only + RLS + `EXPLAIN` + `max_retries=2` |
| **MCP / Tool Calling** | **Tool Index:** Core tools + compact list (`name [kind]: 1-line desc`, ~20 tok/tool) + `search_tools` | Load full JSON schema for top `1–3` matched tools only | Execute through standard auth/sandbox/approval pipeline |
| **Logs / Large Payloads** | Summary stats (line count, error buckets, time range) | Filter/group/dedupe inside sandbox script | Return compact summary only; raw dump never enters LLM context |
| **Agent Rules & Skills** | Always-on rules: hard invariants + 1-line skill triggers (`< 6K` chars total) | Thin `SKILL.md` router (`< 4K` chars): workflow + pointers | Deep tables, templates, rubrics in `references/*.md` (0 tok until needed) |

## 2. Thresholds (When NOT to Layer)
- **Skip progressive discovery** when total context fits in **5–10% of the context window** or revolves around 1 small document.
- **Trigger progressive discovery** when tool/MCP schemas exceed **1–5% of context**, DB has **`>= 15` tables**, or skills/docs exceed **`10K` tokens**.
- **Never nest >1 routing tier** on the same small resource (increases latency and routing errors without improving accuracy).

## 3. Portable Bootstrap Prompt (Copy-Paste to Any Server / Project / Agent)
```text
Áp dụng tư duy Progressive Disclosure (Context Engineering 3 lớp: Index nhẹ -> Mở theo nhu cầu -> Thực thi/Sandbox có phanh cứng) cho dự án này:
1. Đo baseline token/char hiện tại của always-on rules, skills/prompts, RAG chunking, DB schema prompt, và tool/MCP definitions.
2. Tách mọi tài liệu/skill nặng thành 3 lớp: Always-on (< 6K chars chỉ giữ bất biến an toàn + trigger), SKILL.md mỏng (< 4K chars), và references/*.md nạp theo nhu cầu.
3. Với luồng dữ liệu đầu vào:
   - RAG: thêm DocCard (title, summary, word_count, brief, outline) + Breadcrumb Title ([File > Chương > Mục]) cho chunk.
   - Text-to-SQL: 1-line DB Overview -> Top-K Slim DDL (cap <= 5 enum/cột, trần ngân sách token) -> FK Bridge BFS (max_hops=2, bỏ qua bảng nhiễu audit_logs/sessions/migrations) -> Post-LLM AST/RLS/EXPLAIN.
   - Tool/MCP: danh mục gọn (~20 tok/tool) + search_tools nạp full schema top 1-3 tool.
4. Giữ nguyên mọi bất biến bảo mật ở always-on hoặc code deterministic (tuyệt đối không lazy-load quyền/guardrail).
5. Chạy test/verify xanh 100% và báo cáo bảng đo Trước -> Sau (chars/tokens tiết kiệm được).
```
