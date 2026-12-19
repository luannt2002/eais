#!/usr/bin/env python3
"""Unit tests for scripts/uat/harness_library.py."""
import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(__file__))
import harness_library


class TestHarnessLibrary(unittest.TestCase):
    def test_component_tiers(self):
        for comp in ("system_prompt", "memory", "tool_guidance", "subagents", "skills"):
            meta = harness_library.governance_meta(comp)
            self.assertEqual(meta["tier"], "soft")
            self.assertTrue(meta["auto_propose_allowed"])
            self.assertFalse(meta["requires_four_eyes"])

        for comp in ("guardrails", "scripts", "plugins"):
            meta = harness_library.governance_meta(comp)
            self.assertEqual(meta["tier"], "locked")
            self.assertFalse(meta["auto_propose_allowed"])
            self.assertTrue(meta["requires_four_eyes"])

        with self.assertRaises(ValueError):
            harness_library.component_tier("unknown_component")

    def test_compose_higher_is_better(self):
        keep = harness_library.compute_compose_decision(
            baseline={"pass_rate": 0.72},
            candidate={"pass_rate": 0.81},
            component="tool_guidance",
            metric="pass_rate",
            direction="higher",
            min_delta=0.02,
            change="clarify SQL date filter guidance",
        )
        self.assertEqual(keep["decision"], "keep")
        self.assertAlmostEqual(keep["delta"], 0.09)
        self.assertFalse(keep["governance"]["requires_four_eyes"])

        reject = harness_library.compute_compose_decision(
            baseline={"pass_rate": 0.80},
            candidate={"pass_rate": 0.75},
            component="system_prompt",
            metric="pass_rate",
            direction="higher",
            min_delta=0.02,
            change="remove table description",
        )
        self.assertEqual(reject["decision"], "reject")

        noise = harness_library.compute_compose_decision(
            baseline={"pass_rate": 0.80},
            candidate={"pass_rate": 0.805},
            component="skills",
            metric="pass_rate",
            direction="higher",
            min_delta=0.02,
            change="minor phrasing edit",
        )
        self.assertEqual(noise["decision"], "inconclusive")

    def test_compose_lower_is_better_and_locked_component(self):
        res = harness_library.compute_compose_decision(
            baseline={"mae": 12.0},
            candidate={"mae": 8.5},
            component="guardrails",
            metric="mae",
            direction="lower",
            min_delta=0.5,
            change="tighten validation bound",
        )
        self.assertEqual(res["decision"], "keep")
        self.assertTrue(res["governance"]["requires_four_eyes"])
        self.assertIn("4-eyes", res["reason"])

    def test_record_and_load_roundtrip(self):
        with tempfile.TemporaryDirectory() as tmp:
            lib_path = os.path.join(tmp, "memory.jsonl")
            base_path = os.path.join(tmp, "base.json")
            cand_path = os.path.join(tmp, "cand.json")
            with open(base_path, "w", encoding="utf-8") as fh:
                json.dump({"pass_rate": 0.70}, fh)
            with open(cand_path, "w", encoding="utf-8") as fh:
                json.dump({"pass_rate": 0.78}, fh)

            rc = harness_library.main([
                "--library", lib_path,
                "propose-compose",
                "--baseline", base_path,
                "--candidate", cand_path,
                "--component", "tool_guidance",
                "--metric", "pass_rate",
                "--change", "add soft-delete reminder",
                "--record",
            ])
            self.assertEqual(rc, 0)

            lessons = harness_library.load_lessons(lib_path)
            self.assertEqual(len(lessons), 1)
            self.assertEqual(lessons[0]["component"], "tool_guidance")
            self.assertEqual(lessons[0]["decision"], "keep")
            self.assertEqual(lessons[0]["tier"], "soft")

    def test_repo_manifest_audit_passes(self):
        repo_root = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
        manifest = os.path.join(repo_root, ".agents", "harness_manifest.json")
        report = harness_library.audit_manifest(manifest, repo_root=repo_root)
        self.assertTrue(report["ok"], msg=f"audit failed: {report['errors']}")
        self.assertEqual(report["components_declared"], 8)
        self.assertEqual(report["components_expected"], 8)

    def test_manifest_audit_catches_locked_drift(self):
        with tempfile.TemporaryDirectory() as tmp:
            bad = {
                "schema_version": 1,
                "components": [
                    {
                        "component": "guardrails",
                        "tier": "locked",
                        "auto_propose_allowed": True,
                        "requires_human_approval": True,
                        "requires_four_eyes": False,
                        "repo_paths": ["does/not/exist"],
                    }
                ],
            }
            path = os.path.join(tmp, "manifest.json")
            with open(path, "w", encoding="utf-8") as fh:
                json.dump(bad, fh)
            report = harness_library.audit_manifest(path, repo_root=tmp)
            self.assertFalse(report["ok"])
            self.assertTrue(any("auto_propose_allowed" in e for e in report["errors"]))
            self.assertTrue(any("requires_four_eyes" in e for e in report["errors"]))
            self.assertTrue(any("missing repo path" in e for e in report["errors"]))
            self.assertTrue(any("missing canonical component" in e for e in report["errors"]))

    def test_compose_dotted_metric_for_dynamic_qa_report(self):
        base = {"summary": {"pass_rate_pct": 82.0, "wall_p95_ms": 1400.0}}
        cand = {"summary": {"pass_rate_pct": 91.5, "wall_p95_ms": 1150.0}}
        res = harness_library.compute_compose_decision(
            baseline=base,
            candidate=cand,
            component="system_prompt",
            metric="summary.pass_rate_pct",
            direction="higher",
            min_delta=1.0,
            change="clarify project pack join hint",
        )
        self.assertEqual(res["decision"], "keep")
        self.assertAlmostEqual(res["delta"], 9.5)

        lat = harness_library.compute_compose_decision(
            baseline=base,
            candidate=cand,
            component="tool_guidance",
            metric="summary.wall_p95_ms",
            direction="lower",
            min_delta=50.0,
            change="add template-first hint",
        )
        self.assertEqual(lat["decision"], "keep")
        self.assertAlmostEqual(lat["improvement"], 250.0)

        with self.assertRaises(ValueError):
            harness_library.resolve_metric(base, "summary.missing_key")

    def test_suggest_patches_from_dynamic_qa_report(self):
        report = {
            "pack": "sample_pack.json",
            "seed": 42,
            "summary": {
                "total": 10,
                "passed": 7,
                "failed": 3,
                "avg_tokens_per_sql": 3100.5,
                "semantic_warnings": {"missing_soft_delete": 2, "select_star": 0},
                "unified_ask_total": 4,
                "unified_ask_passed": 3,
            },
        }
        out = harness_library.suggest_patches_from_report(report)
        self.assertEqual(out["proposal_count"], 4)
        comps = [p["governance"]["component"] for p in out["proposals"]]
        self.assertIn("tool_guidance", comps)
        self.assertIn("system_prompt", comps)
        self.assertIn("subagents", comps)
        for p in out["proposals"]:
            self.assertEqual(p["governance"]["tier"], "soft")

        clean = harness_library.suggest_patches_from_report({
            "summary": {"total": 10, "passed": 10, "failed": 0, "semantic_warnings": {}}
        })
        self.assertEqual(clean["proposal_count"], 1)
        self.assertEqual(clean["proposals"][0]["governance"]["component"], "memory")

    def test_confounded_keep_rejected_and_index_rebuilt(self):
        with tempfile.TemporaryDirectory() as tmp:
            lib_path = os.path.join(tmp, "qa_memory.jsonl")
            rc_bad = harness_library.main([
                "--library", lib_path,
                "record",
                "--component", "skills",
                "--scope", "universal",
                "--decision", "keep",
                "--verdict", "confounded",
                "--signal", "changed 3 components at once",
                "--change", "bundled edits",
            ])
            self.assertEqual(rc_bad, 1)

            rc_ok = harness_library.main([
                "--library", lib_path,
                "record",
                "--component", "skills",
                "--scope", "universal",
                "--decision", "keep",
                "--verdict", "helped",
                "--cue", "when SQL join spans soft-deleted child table",
                "--lesson", "add explicit soft-delete filter check in tool_guidance",
                "--signal", "2/10 rollouts omitted deleted_at IS NULL",
                "--change", "added soft-delete rule",
                "--evidence", "run-01 vs run-02",
            ])
            self.assertEqual(rc_ok, 0)

            idx_path, count = harness_library.rebuild_memory_index(lib_path)
            self.assertEqual(count, 1)
            with open(idx_path, encoding="utf-8") as fh:
                idx_text = fh.read()
            self.assertIn("when SQL join spans soft-deleted child table", idx_text)
            self.assertIn("`helped`", idx_text)

    def test_surface_budget_catches_untriggered_skill_and_budget_overflow(self):
        with tempfile.TemporaryDirectory() as tmp:
            os.makedirs(os.path.join(tmp, "rules"))
            os.makedirs(os.path.join(tmp, "skills", "orphan-skill"))
            with open(os.path.join(tmp, "rules", "always.md"), "w", encoding="utf-8") as fh:
                fh.write("x" * 120)
            with open(os.path.join(tmp, "skills", "orphan-skill", "SKILL.md"), "w", encoding="utf-8") as fh:
                fh.write("---\nname: wrong-name\ndescription: demo\n---\nbody\n")
            manifest = {
                "schema_version": 2,
                "surface_budgets": {
                    "always_on_paths": ["rules/always.md"],
                    "always_on_max_chars": 50,
                    "skills_dir": "skills",
                    "require_skill_frontmatter_match": True,
                    "require_skill_trigger_in_always_on": True,
                },
                "components": [
                    {
                        "component": comp,
                        "tier": meta["tier"],
                        "dimension": meta["dimension"],
                        "context_cost": meta["context_cost"],
                        "auto_propose_allowed": meta["tier"] == "soft",
                        "requires_human_approval": True,
                        "requires_four_eyes": meta["tier"] == "locked",
                        "repo_paths": ["rules/always.md"],
                    }
                    for comp, meta in harness_library.COMPONENT_SPECS.items()
                ],
            }
            mpath = os.path.join(tmp, "manifest.json")
            with open(mpath, "w", encoding="utf-8") as fh:
                json.dump(manifest, fh)
            report = harness_library.audit_manifest(mpath, repo_root=tmp)
            self.assertFalse(report["ok"])
            self.assertTrue(any("exceeding cap 50" in e for e in report["errors"]))
            self.assertTrue(any("must match directory 'orphan-skill'" in e for e in report["errors"]))
            self.assertTrue(any("untriggered dead weight" in e for e in report["errors"]))


if __name__ == "__main__":
    unittest.main()
