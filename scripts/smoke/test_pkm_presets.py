"""Offline checks for model-family policies and inventory reporting."""

import json
from pathlib import Path
import subprocess
import unittest


ROOT = Path(__file__).resolve().parents[2]
CATALOG = ROOT / "config/pkm_model_presets.json"
GROUPS = json.loads(CATALOG.read_text())["groups"]
BY_ID = {group["id"]: group for group in GROUPS}


class PresetTests(unittest.TestCase):
    def test_tiers_and_manual_selection(self):
        names = [name for g in GROUPS for name in [g["id"], *g.get("aliases", [])]]
        self.assertEqual(len(names), len(set(names)))
        for name in ("pkm-chat", "pkm-code", "pkm-private", "pkm-vision"):
            self.assertTrue(BY_ID[name]["members"][0]["model"].endswith("-terra"), name)
        for name in ("pkm-chat", "pkm-vision"):
            self.assertEqual(BY_ID[name]["members"][1], {"provider": "gemini", "model": "gemini-4-hydrogen"})
        self.assertTrue(BY_ID["pkm-reason"]["members"][0]["model"].endswith("-sol"))
        for group in GROUPS:
            for member in group["members"]:
                if member["model"].endswith("-astra"):
                    self.assertEqual((group["id"], group["selection"], group["tasks"], group["strategy"]),
                                     ("pkm-astra", "manual_only", [], "pinned"))
                if member["model"].endswith("-sol"):
                    self.assertEqual(group.get("selection"), "difficult_task")
        self.assertTrue(BY_ID["pkm-astra"]["members"][0]["model"].endswith("-astra"))
        self.assertEqual([m["provider"] for m in BY_ID["pkm-private"]["members"]], ["openai"])
        self.assertIn("no_external_egress", BY_ID["pkm-local"]["requires"])
        rebuilt = "nexus/Qwen3-Reranker-0.6B:rebuilt-q8_0"
        for alias, target, selection in [
            ("pkm-rerank", rebuilt, "default"),
            ("pkm-rerank-0.6b", rebuilt, "manual_only"),
            ("pkm-rerank-4b", "dengcao/Qwen3-Reranker-4B:Q4_K_M", "manual_only"),
        ]:
            group = BY_ID[alias]
            self.assertIn("no_external_egress", group["requires"], alias)
            self.assertEqual((group["kind"], group["strategy"], group["selection"]), ("rerank", "pinned", selection), alias)
            self.assertEqual(group["members"], [{"provider": "ollama", "model": target}], alias)
        self.assertEqual(BY_ID["pkm-rerank-cloudflare"]["members"],
                         [{"provider": "cloudflare", "model": "@cf/baai/bge-reranker-base"}])
        self.assertEqual(BY_ID["pkm-rerank-cloudflare"]["strategy"], "pinned")
        self.assertEqual(BY_ID["pkm-rerank-voyage"]["members"], [{"provider": "voyage", "model": "rerank-3"}])
        self.assertEqual(BY_ID["pkm-rerank-voyage"]["strategy"], "pinned")

    def test_two_distinct_embedding_spaces(self):
        spaces = [g for g in GROUPS if g["kind"] == "embedding"]
        self.assertEqual(len(spaces), 2)
        self.assertEqual(len({g["space"]["id"] for g in spaces}), 2)
        self.assertTrue(all(g["strategy"] == "pinned" and len(g["members"]) == 1 for g in spaces))
        self.assertIn("pkm-embed-openai", BY_ID["pkm-embed"]["aliases"])
        self.assertEqual(BY_ID["pkm-embed"]["space"]["dimensions"], 1536)
        local = BY_ID["pkm-embed-local"]["space"]
        self.assertEqual(local["dimensions"], 768)
        self.assertRegex(local["model_digest"], r"^sha256:[a-f0-9]{64}$")
        self.assertNotEqual(local["document_prefix"], local["query_prefix"])

    def test_image_inventory_and_chat_profiles(self):
        entries = [
            {"id": g["members"][0]["model"], "kind": "image", "test_profiles": ["openai-chat"]}
            for g in GROUPS if g["kind"] == "image"
        ]
        entries.append({"id": BY_ID["pkm-code"]["members"][0]["model"], "kind": "chat",
                        "test_profiles": ["openai-chat"]})
        registry = {"providers": [{"id": "openai", "available": True, "model_entries": entries}]}
        result = subprocess.run(["jq", "--slurpfile", "presets", str(CATALOG), "-f",
                                 str(ROOT / "scripts/smoke/pkm_preset_inventory.jq")],
                                input=json.dumps(registry), capture_output=True, text=True, check=True)
        rows = {row["id"]: row for row in json.loads(result.stdout)}
        for name in ("pkm-image", "pkm-image-edit", "pkm-code"):
            self.assertEqual(rows[name]["members"][0]["status"], "listed_no_test_profile")
        self.assertEqual(rows["pkm-chat"]["members"][0]["status"], "listed")
        self.assertEqual(BY_ID["pkm-rerank"]["discovery"]["providers"], ["ollama"])


if __name__ == "__main__":
    unittest.main()
