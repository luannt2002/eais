# EAIS Verify — Decision Log & 6 CLI Standards

## 1. Decision Log (Multi-Step Tasks)
Initialize an append-only `.tsv` proof log (`timestamp`, `decision`, `why`, `evidence`, `outcome`):
```bash
go run ./.agents/skills/eais-verify/scripts/verify_diff.go proof-template --dry-run
```

## 2. 6 Mandatory CLI Standards (New Tools in `cmd/` or `scripts/`)
1. **Composable:** Deep module with crisp stdin/stdout/exit-code contracts.
2. **`--dry-run`:** Required on every command with write/delete side effects.
3. **Subcommands:** Reveal capabilities gradually (*progressive disclosure*).
4. **Actionable errors:** Tell the caller the exact next command/fix to run.
5. **`--help`:** Clear usage with concrete examples.
6. **`--json`:** Machine-readable output for agent/CI parsing.
