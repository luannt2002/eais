#!/usr/bin/env python3
"""Completeness & semantic lint for a declarative Project Agent Pack.

Prints every missing or defective item as a concrete question to ask the project owner,
so an agent can take the output and interview the project until the pack is complete.
Exit code 0 only when no BLOCKER remains.
"""
import argparse
import json
import re
import sys

ENV_NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
RAW_DSN_RE = re.compile(r"(?i)(postgres(ql)?|mysql)://[^\s\"']*:[^\s\"']*@")
TABLE_CLAUSE_RE = re.compile(
    r"(?i)\b(?:from|join)\s+(?:only\s+)?([^\s;()]+(?:\s*(?:as\s+)?[a-z_][a-z0-9_]*)?(?:\s*,\s*(?:only\s+)?[^\s;()]+(?:\s*(?:as\s+)?[a-z_][a-z0-9_]*)?)*)"
)
IDENT_HEAD_RE = re.compile(r'^\s*(?:only\s+)?(?:"?([a-zA-Z_][a-zA-Z0-9_]*)"?\.)?"?([a-zA-Z_][a-zA-Z0-9_]*)"?')
PARAM_RE = re.compile(r"\{\{\s*([a-zA-Z_][a-zA-Z0-9_]*)\s*\}\}")
FORBIDDEN_WRITE_RE = re.compile(
    r"(?i)\b(insert|update|delete|drop|alter|create|truncate|grant|revoke|copy|call|do|set)\b"
)
SELECT_STAR_RE = re.compile(r"(?i)\bselect\s+(?:distinct\s+)?(?:\*|[a-z_][a-z0-9_]*\.\*)")
LE_TO_DATE_RE = re.compile(r"(?i)<=\s*'\{\{\s*to_date\s*\}\}'")
AGG_FUNC_RE = re.compile(r"(?i)\b(count|sum|avg|min|max)\s*\(")
LIMIT_RE = re.compile(r"(?i)\blimit\s+\d+\b")
GROUP_BY_RE = re.compile(r"(?i)\bgroup\s+by\b")


def extract_table_refs(sql):
    refs = set()
    for clause in TABLE_CLAUSE_RE.findall(sql):
        for part in clause.split(","):
            m = IDENT_HEAD_RE.match(part)
            if m:
                refs.add(m.group(2).lower())
    return refs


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
    table_set = set(tables)
    need(tables, "Q3. Danh sách bảng nghiệp vụ lõi (tối đa ~15) mà agent được phép đọc là gì?")
    need(len(tables) <= 25, "Q3. allowed_tables quá rộng (>25); thu hẹp về các bảng lõi để Schema Linking chính xác.", "W")

    tables_semantic = pack.get("tables_semantic") or []
    sem_cols = {}
    for t in tables_semantic:
        tname = str(t.get("name", "")).lower().strip()
        if tname:
            sem_cols[tname] = {str(c.get("name", "")).lower().strip() for c in (t.get("columns") or []) if c.get("name")}
    if tables_semantic:
        missing_sem = sorted(table_set - set(sem_cols.keys()))
        need(not missing_sem, f"Q3. Bảng trong allowed_tables thiếu định nghĩa trong tables_semantic: {missing_sem}.")

    for idx, rel in enumerate(pack.get("relationships") or []):
        ft = str(rel.get("from_table", "")).lower().strip()
        fc = str(rel.get("from_column", "")).lower().strip()
        tt = str(rel.get("to_table", "")).lower().strip()
        tc = str(rel.get("to_column", "")).lower().strip()
        need(ft and fc and tt and tc, f"Q3[rel#{idx}]. relationships phải dùng schema chuẩn {{from_table, from_column, to_table, to_column, kind}}.")
        if ft and tt:
            need(ft in table_set and tt in table_set, f"Q3[rel#{idx}]. Relationship tham chiếu bảng ngoài allowed_tables: {ft} -> {tt}.")
            if sem_cols:
                need(fc in sem_cols.get(ft, set()), f"Q3[rel#{idx}]. Cột {ft}.{fc} không tồn tại trong tables_semantic.")
                need(tc in sem_cols.get(tt, set()), f"Q3[rel#{idx}]. Cột {tt}.{tc} không tồn tại trong tables_semantic.")

    el = pack.get("entity_lookup") or {}
    need(all(el.get(k) for k in ("table", "id_column", "name_column")), "Q4. Đối tượng chính người dùng hay nhắc tên (bot/khách hàng/cửa hàng) nằm ở bảng nào, cột ID và cột tên là gì, cột nào giúp phân biệt khi trùng tên (SĐT/kênh)?")
    if el.get("table"):
        el_tbl = str(el["table"]).lower()
        need(el_tbl in table_set, "Q4. entity_lookup.table phải nằm trong allowed_tables.")
        if sem_cols and el_tbl in sem_cols:
            for key in ("id_column", "name_column"):
                col = str(el.get(key, "")).lower()
                if col:
                    need(col in sem_cols[el_tbl], f"Q4. entity_lookup.{key} ({el_tbl}.{col}) không tồn tại trong tables_semantic.")
            for mc in el.get("meta_columns") or []:
                need(str(mc).lower() in sem_cols[el_tbl], f"Q4. entity_lookup.meta_columns ({el_tbl}.{mc}) không tồn tại trong tables_semantic.")

    need(pack.get("business_rules"), "Q5. Các định nghĩa nghiệp vụ cố định là gì (ví dụ 'user mới' đếm theo bảng/cột nào, loại bản ghi đã xóa thế nào, trạng thái nào được tính là hợp lệ)?")
    need(pack.get("required_slots") or pack.get("default_slots"), "Q6. Với câu hỏi thống kê, những thông tin bắt buộc phải hỏi lại người dùng là gì (đối tượng nào, khoảng thời gian nào, kênh nào)?", "W")
    has_col_enums = any(
        c.get("enum_values")
        for t in tables_semantic
        for c in (t.get("columns") or [])
    )
    need(pack.get("enum_values") or has_col_enums, "Q7. Các cột trạng thái/loại dạng mã số có ý nghĩa gì (ví dụ status 1/3)?", "W")

    templates = pack.get("sql_templates") or []
    need(templates, "Q8. Liệt kê 3-5 báo cáo hay hỏi nhất (đếm, tổng, danh sách theo thời gian) kèm SQL chuẩn đã được người phụ trách xác nhận.")
    for tpl in templates:
        tid = tpl.get("id", "?")
        sql = str(tpl.get("sql_template", ""))
        params = tpl.get("parameters") or []
        declared = {p.get("name") for p in params}
        required_params = {p.get("name") for p in params if p.get("required")}
        used = set(PARAM_RE.findall(sql))
        need(not (used - declared), f"Q8[{tid}]. Template dùng tham số chưa khai báo: {sorted(used - declared)}.")
        need(not FORBIDDEN_WRITE_RE.search(sql), f"Q8[{tid}]. Template chứa câu lệnh ghi/xóa/DDL — chỉ được phép SELECT.")
        need(";" not in sql.rstrip(" ;\t\r\n"), f"Q8[{tid}]. Template chứa dấu chấm phẩy nhiều câu lệnh.")
        need(not SELECT_STAR_RE.search(sql), f"Q8[{tid}]. Template không được dùng SELECT *.")
        need(not LE_TO_DATE_RE.search(sql), f"Q8[{tid}]. Template so sánh <= '{{{{to_date}}}}' sẽ cắt dữ liệu ngày cuối; hãy dùng < ('{{{{to_date}}}}'::date + INTERVAL '1 day').")
        refs = extract_table_refs(sql)
        outside = refs - table_set
        need(not outside, f"Q8[{tid}]. Template dùng bảng ngoài allowed_tables: {sorted(outside)}.")
        tpl_allowed = {str(t).lower() for t in (tpl.get("allowed_tables") or [])}
        if tpl_allowed:
            need(not (refs - tpl_allowed), f"Q8[{tid}]. Template dùng bảng ngoài template.allowed_tables: {sorted(refs - tpl_allowed)}.")
        is_single_agg = bool(AGG_FUNC_RE.search(sql)) and not bool(GROUP_BY_RE.search(sql))
        if not is_single_agg:
            need(bool(LIMIT_RE.search(sql)), f"Q8[{tid}]. Template trả về nhiều dòng cần có LIMIT rõ ràng.", "W")
        sample = tpl.get("sample_params") or {}
        need(bool(sample), f"Q8[{tid}]. Cho ví dụ tham số thật để chạy thử template.", "W")
        if sample and required_params:
            missing_sample = sorted(required_params - set(sample.keys()))
            need(not missing_sample, f"Q8[{tid}]. sample_params thiếu tham số bắt buộc: {missing_sample}.", "W")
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
