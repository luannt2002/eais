# EAIS Dual-Lane Architecture & Product Roadmap
*(1 Shared Core · 2 Parallel Lanes: `AI Gateway` vs. `AI Governance` · Anti-Over-Engineering)*

> **Trạng thái:** Chốt định vị kiến trúc (2026-12-19). Mọi tính năng mới phải thuộc rõ **Shared Core**, **Lane 1 (`AI Gateway`)**, hoặc **Lane 2 (`AI Governance`)** — chấm dứt mở rộng tràn lan khi chưa có traffic thật.

---

## 1. Định vị lại Bản chất Sản phẩm (Product Pivot)

- **EAIS KHÔNG phải web app chat cạnh tranh với giao diện CRM/Chat của người dùng cuối.** End-user luôn tương tác ngay trong ứng dụng nghiệp vụ của họ (CRM, hệ thống nhắn tin, cổng nội bộ); `ui/web` trên EAIS chỉ đóng vai trò **Admin / Ops / Governance Control Room** (đã xóa `HomePage.tsx` và khóa `/query` thành **Bot Playground** chỉ dành cho Admin kiểm thử).
- **Quy tắc 80 / 20 (Tránh lãng phí tiền LLM):**
  - **80% nhu cầu lặp lại** (báo cáo định kỳ, lọc danh sách, CRUD chuẩn): dùng **FE/BE của ứng dụng gốc** hoặc **`Template-First` (`sql_templates`, `0đ` token, `< 5ms`)**.
  - **20% nhu cầu thật sự cần EAIS:** kiểm soát bảo mật/DLP tập trung đa ứng dụng, đo chi phí VND + BYOK đa model, tra cứu tài liệu chính sách BiTemporal, truy vấn ad-hoc đa CSDL có kiểm duyệt AST/Pipeline, và kiểm toán 4 mắt.
- **1 Repo — 1 Binary — 2 Chế độ triển khai (KHÔNG clone thành 2 repo riêng):** Tách bằng profile cấu hình (`EAIS_PROFILE=gateway` vs `EAIS_PROFILE=full`) để 100% lõi bảo mật dùng chung và khách hàng nâng cấp liền mạch từ Gateway lên Governance.

---

## 2. Ranh giới Kiến trúc: 1 Shared Core + 2 Luồng Song Song

```text
                        ┌──────────────────────────────────────────────┐
                        │           SHARED CORE (Dùng chung 100%)      │
                        │  • core/{contracts,auth,policy} (RBAC O(1))  │
                        │  • platform/{pgstore,keyvault,httpsec}       │
                        │  • reliability/guard (DLP, Anti-Inject)      │
                        │  • observability/traces (VND Cost + Audit)   │
                        └──────────────────────┬───────────────────────┘
                                               │
                     ┌─────────────────────────┴─────────────────────────┐
                     ▼                                                   ▼
   ┌───────────────────────────────────────┐   ┌──────────────────────────────────────────┐
   │  LANE 1: AI GATEWAY (API-First)       │   │  LANE 2: AI GOVERNANCE (Control Plane)   │
   ├───────────────────────────────────────┤   ├──────────────────────────────────────────┤
   │  • intelligence/models (BYOK Proxy,   │   │  • data/ingestion + intelligence/rag     │
   │    Failover, Fast→Strong cascade)     │   │    (BiTemporal RAG: valid_from/valid_to) │
   │  • Rate-limit & Quota theo tenant     │   │  • reliability/validation (*big.Rat S9)  │
   │  • S9 DLP vào/ra + đo chi phí VND     │   │  • execution/{dataguard,sqlguard,        │
   │  • Overhead vài ms, không qua RAG/HITL│   │    approvals,workflow} (Multi-DB + 4 mắt)│
   │                                       │   │  • Compliance Export ISO/NĐ13 + Console  │
   └───────────────────────────────────────┘   └──────────────────────────────────────────┘
```

### Ma trận Ranh giới Module

| Thành phần | Thuộc tầng nào? | Chạy ở `gateway`? | Chạy ở `full`? | Ghi chú ranh giới |
| :--- | :--- | :---: | :---: | :--- |
| `core/auth`, `core/policy`, `core/contracts` | **Shared Core** | Có | Có | AuthN/JWT/API Key, RBAC Default-Deny, trần quyền |
| `platform/keyvault`, `platform/httpsec`, `platform/pgstore` | **Shared Core** | Có | Có | BYOK AES-256-GCM, Rate-limit, PG `FORCE RLS` |
| `reliability/guard` (DLP, Anti-Injection, Prompt Leak) | **Shared Core** | Có | Có | Chặn rò PII/bí mật & Prompt Injection ở cả 2 luồng |
| `observability/traces` (Cost VND, Audit SHA-256) | **Shared Core** | Có | Có | Đo chi phí theo tenant/workspace, chuỗi kiểm toán |
| `intelligence/models` (Gateway, Failover, Cascade) | **Lane 1 (`AI Gateway`)** | Có | Có | Proxy đa nhà cung cấp LLM, không hardcode model |
| `data/ingestion`, `intelligence/rag` | **Lane 2 (`AI Governance`)** | Không | Có | Nạp PDF/DOCX/XLSX BiTemporal, Hybrid RAG + CRAG |
| `execution/dataguard`, `execution/sqlguard` | **Lane 2 (`AI Governance`)** | Không | Có | Multi-DB (`postgres`/`mysql`/`mongodb`) + Generic Metadata CRM |
| `execution/approvals`, `execution/toolcalling`, `execution/workflow` | **Lane 2 (`AI Governance`)** | Không | Có | Duyệt 4 mắt (HITL), Điều phối gọi Tool + vá JSON LLM, & DAG Workflow có `Checkpoint` |
| `execution/reconcile` (`settle`, `dedup_conflict`, `batch_reconcile`) | **Lane 2C (`Reconciliation` — Optional)** | Không | Tùy chọn | Đối soát chứng từ & số liệu 2 phía bằng `*big.Rat` (0 token LLM) |
| `execution/discrepancy` (`C0–C7`, `Idempotency Ledger`, `Read-Back Verify`) | **Lane 2C (`Discrepancy Ticket` — Optional)** | Không | Tùy chọn | Lập phiếu báo lệch số liệu có kiểm toán nguyên tử 3 bảng (0 token LLM) |
| `ui/web` (`Analytics`, `Access`) | **Lane 1 + 2 (Admin)** | Gọn | Đầy đủ | Quản trị key, hạn mức và chi phí VND |
| `ui/web` (`Workspaces`, `Bots`, `Ingest`, `Evidence`, `Governance`) | **Lane 2 (Admin)** | Không | Có | Chỉ bật cho Admin / Approver / Auditor |

---

## 3. Hai Case Study Độc Lập & Lộ trình Triển khai Thực chiến

### Case Study 1 — `AI Gateway` Sidecar (Ưu tiên triển khai trước — Tuần 1–2)
- **Bối cảnh:** Hệ sinh thái gồm nhiều ứng dụng nghiệp vụ (CRM metadata-driven, hệ thống nhắn tin/chiến dịch, và các vertical tiếp theo). Mỗi app **giữ nguyên Auth, RBAC, UI và CRUD chuẩn** của mình — không đồng bộ lại user/quyền sang EAIS.
- **EAIS làm đúng 4 việc qua HTTP API nội bộ:**
  1. **BYOK LLM Proxy & Failover:** Tập trung khóa API mã hóa, đổi model không phải sửa code các app con.
  2. **S9 DLP & Anti-Injection:** Quét đầu vào/đầu ra chặn rò mật khẩu, token, CCCD, dữ liệu nhạy cảm.
  3. **Đo chi phí VND & Quota:** Báo cáo chi phí LLM theo từng app/workspace/bot theo thời gian thực.
  4. **Audit Log tập trung:** Lưu vết mọi lượt gọi AI độc lập với DB của ứng dụng gốc.
- **Tiêu chí đạt (Go / No-Go sau 14 ngày):**
  - Ít nhất **1 ứng dụng thật** định tuyến 100% traffic LLM qua EAIS Gateway ổn định (p95 overhead `< 30ms`).
  - Xem được bảng chi phí VND và số ca chặn DLP thật trên màn hình `Analytics` / `Governance`.

### Case Study 2 — `AI Governance` Full Control Plane (Mở rộng sau khi Case 1 có traffic thật — Tuần 3–6)
- **Bối cảnh:** Doanh nghiệp B2B có nhiều hệ thống dữ liệu rời rạc + kho tài liệu quy định/hợp đồng thay đổi theo thời gian, cần kiểm toán độc lập (ISO / NĐ13).
- **EAIS giải quyết 3 bài toán mà FE/BE truyền thống không làm được:**
  1. **BiTemporal Knowledge + Exact Fidelity (`*big.Rat`):** Hỏi đáp chính sách/hợp đồng có dẫn chứng từng đoạn, tự loại bản hết hiệu lực, không bịa số.
  2. **Multi-DB & Generic CRM Ad-hoc Analytics:** Dùng `execution/dataguard` (`DriverRegistry` + `GenericMetadataAdapter` + `BotHarnessComposer` + `Template-First` + `EXPLAIN` DryRun) cho câu hỏi đột xuất ngoài dashboard sẵn có.
  3. **Controlled Write (4-Eyes HITL) & Audit Export:** Mọi thao tác ghi qua `ValidateWritePlan` + duyệt 4 mắt + xuất gói kiểm toán SHA-256.
- **Tiêu chí đạt (Go / No-Go):**
  - Có ít nhất **1 phòng ban / khách hàng thật** sử dụng hằng tuần cho bài toán tra cứu tài liệu hoặc báo cáo đột xuất có kiểm toán.
  - Mọi tinh chỉnh Bot Harness chạy offline qua quy trình `.agents/skills/eais-harness-evolver/SKILL.md` (`Propose → Probe → Compose → Reflect`).

---

## 4. Kỷ luật Cắt lỗ & Chống Over-Engineering

1. **Đóng băng mở rộng UI quản trị mới** cho đến khi Case Study 1 có traffic production thật.
2. **Không xây lại tính năng CRUD/Dashboard cố định bằng LLM:** Nếu 1 câu hỏi lặp lại hằng ngày, chuyển ngay thành `sql_templates` (`0đ`) hoặc API/UI của app gốc.
3. **Cổng đánh giá 14 ngày:** Nếu sau 14 ngày vẫn chưa có request thật từ ứng dụng nghiệp vụ đi qua **Lane 1 (`AI Gateway`)**, dừng đầu tư phát triển nền tảng và chỉ giữ lại các package lõi (`execution/dataguard`, `execution/sqlguard`, `reliability/validation`) làm thư viện dùng lại.
