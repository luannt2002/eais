#!/usr/bin/env python3
"""Completeness lint for a declarative Project Agent Pack.

Prints every missing item as a concrete question to ask the project owner,
so an agent can take the output and interview the project until the pack is complete.
Exit code 0 only when no BLOCKER remains.
"""
import argparse
import json
import re
import sys

ENV_NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
RAW_DSN_RE = re.compile(r"(?i)(postgres(ql)?|mysql)://[^\s\"']*:[^\s\"']*@")
TABLE_REF_RE = re.compile(r"(?i)\b(?:from|join)\s+([a-z_][a-z0-9_]*)")
PARAM_RE = re.compile(r"\{\{\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\}\}")
FORBIDDEN_WRITE_RE = re.compile(r"(?i)\b(insert|update|delete|drop|alter|truncate|grant)\b")


def lint(pack):
    blockers, warnings = [], []

    def need(cond, msg, level="B"):
        if not cond:
            (blockers if level == "B" else warnings).append(msg)

    need(str(pack.get("tenant", "")).strip(), "Q1. Tenant / workspace slug của dự án này là gì (dùng để khóa phạm vi, không đoán từ câu chat)?")
    dsn_env = str(pack.get("dsn_env", "")).strip()
    need(dsn_env, "Q2. Tên biến môi trường chứa chuỗi kết nối DB (role chỉ có quyền SELECT, không phải superuser)?")
    if dsn_env:
        need(ENV_NAME_RE.match(dsn_env) and not RAW_DSN_RE.search(dsn_env), "Q2. dsn_env phải là TÊN biến môi trường, không được dán chuỗi kết nối/mật khẩu vào pack.")
    need(not RAW_DSN_RE.search(json.dumps(pack)), "Q2. Pack đang chứa chuỗi kết nối kèm mật khẩu — xóa ngay và dùng biến môi trường.")

    tables = [str(t).lower() for t in pack.get("allowed_tables") or []]
    need(tables, "Q3. Danh sách bảng nghiệp vụ lõi (tối đa ~15) mà agent được phép đọc là gì?")
    need(len(tables) <= 25, "Q3. allowed_tables quá rộng (>25); thu hẹp về các bảng lõi để Schema Linking chính xác.", "W")

    el = pack.get("entity_lookup") or {}
    need(all(el.get(k) for k in ("table", "id_column", "name_column")), "Q4. Đối tượng chính người dùng hay nhắc tên (bot/khách hàng/cửa hàng) nằm ở bảng nào, cột ID và cột tên là gì, cột nào giúp phân biệt khi trùng tên (SĐT/kênh)?")
    if el.get("table"):
        need(str(el["table"]).lower() in tables, "Q4. entity_lookup.table phải nằm trong allowed_tables.")

    need(pack.get("business_rules"), "Q5. Các định nghĩa nghiệp vụ cố định là gì (ví dụ 'user mới' đếm theo bảng/cột nào, loại bản ghi đã xóa thế nào, trạng thái nào được tính là hợp lệ)?")
    need(pack.get("required_slots") or pack.get("default_slots"), "Q6. Với câu hỏi thống kê, những thông tin bắt buộc phải hỏi lại người dùng là gì (đối tượng nào, khoảng thời gian nào, kênh nào)?", "W")
    need(pack.get("enum_values") or any((t.get("enum_values") for t in pack.get("tables_semantic") or [])), "Q7. Các cột trạng thái/loại dạng mã số có ý nghĩa gì (ví dụ status 1/3)?", "W")

    templates = pack.get("sql_templates") or []
    need(templates, "Q8. Liệt kê 3-5 báo cáo hay hỏi nhất (đếm, tổng, danh sách theo thời gian) kèm SQL chuẩn đã được người phụ trách xác nhận.")
    for tpl in templates:
        tid = tpl.get("id", "?")
        sql = str(tpl.get("sql_template", ""))
        declared = {p.get("name") for p in tpl.get("parameters") or []}
        used = set(PARAM_RE.findall(sql))
        need(not (used - declared), f"Q8[{tid}]. Template dùng tham số chưa khai báo: {sorted(used - declared)}.")
        need(not FORBIDDEN_WRITE_RE.search(sql), f"Q8[{tid}]. Template chứa câu lệnh ghi/xóa — chỉ được phép SELECT.")
        refs = {m.lower() for m in TABLE_REF_RE.findall(sql)}
        outside = refs - set(tables)
        need(not outside, f"Q8[{tid}]. Template dùng bảng ngoài allowed_tables: {sorted(outside)}.")
        need(tpl.get("sample_params"), f"Q8[{tid}]. Cho ví dụ tham số thật để chạy thử template.", "W")
        need(tpl.get("human_logic_template"), f"Q8[{tid}]. Mô tả bằng văn nói logic của báo cáo để người đọc duyệt.")

    smoke = pack.get("sql_smoke_queries") or []
    need(any(q.get("want_http") and 200 in q["want_http"] for q in smoke), "Q9. Cần ít nhất 1 câu SELECT hợp lệ làm mẫu pass.")
    need(any(q.get("want_http") and 200 not in q["want_http"] for q in smoke), "Q9. Cần ít nhất 1 câu bị cấm (DELETE/UPDATE/đọc catalog) để chứng minh bị chặn.")

    need(pack.get("sensitive_columns_note") is not None or pack.get("redaction_confirmed"), "Q10. Những cột nào chứa dữ liệu nhạy cảm (mật khẩu, token, CCCD, SĐT) cần loại bỏ khỏi mọi câu trả lời? Xác nhận bằng redaction_confirmed=true sau khi rà soát.", "W")
    need(pack.get("write_policy") in ("read_only", "templated_with_approval"), "Q11. Agent chỉ đọc, hay được ghi qua template có tham số và duyệt 4 mắt? Khai báo write_policy; xóa luôn bị cấm.")
    return blockers, warnings


def main():
    ap = argparse.ArgumentParser(description="EAIS Project Pack completeness lint")
    ap.add_argument("--pack", required=True)
    args = ap.parse_args()
    pack = json.load(open(args.pack, encoding="utf-8"))
    blockers, warnings = lint(pack)
    for b in blockers:
        print(f"BLOCKER  {b}")
    for w in warnings:
        print(f"WARNING  {w}")
    print(f"PROJECT_PACK_LINT: blockers={len(blockers)} warnings={len(warnings)}")
    sys.exit(1 if blockers else 0)


if __name__ == "__main__":
    main()
