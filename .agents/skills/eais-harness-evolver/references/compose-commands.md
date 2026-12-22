# Harness Evolver — `propose-compose` CLI & Anti-Poisoning Reference

## 1. `propose-compose` Command Template
```bash
python3 scripts/uat/harness_library.py propose-compose \
  --baseline .uat/base.json --candidate .uat/cand.json \
  --component tool_guidance --metric summary.pass_rate_pct \
  --direction higher --min-delta 1.0 \
  --cue "when querying generic JSONB CRM modules across shared tables" \
  --lesson "compile explicit module discriminator and PhysicalPath via GenericMetadataAdapter" \
  --change "add module discriminator reminder in tool_guidance" --record
```

## 2. Anti-Poisoning & Governance Rules
- Never record `decision=keep` with `verdict=confounded` (CLI blocks it automatically).
- If metric delta falls within noise band (`inconclusive`), discard the candidate edit and record `KEEP_BASE`.
- Rebuild the scannable index after any kept entry: `python3 scripts/uat/harness_library.py rebuild-index`.
