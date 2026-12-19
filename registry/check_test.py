"""Tests of check.py's rules, offline: uv run --with jsonschema --with pytest pytest registry"""

import copy
import json
from pathlib import Path

import check

REGISTRY = json.loads((Path(__file__).parent / "registry.json").read_text())


def changed(edit):
    r = copy.deepcopy(REGISTRY)
    edit(r["plugins"][1])
    return check.problems(r)


def test_the_published_registry_breaks_no_rule():
    assert check.problems(REGISTRY, REGISTRY) == []


def test_a_forbidden_privilege_is_refused():
    out = changed(lambda p: p["pve"][0]["privs"].append("VM.PowerMgmt"))
    assert any("VM.PowerMgmt" in line for line in out)


def test_a_path_names_only_its_settings():
    out = changed(lambda p: p["pve"].append({"path": "/storage/{other}", "privs": ["Datastore.Audit"]}))
    assert any("{other}" in line for line in out)


def test_a_setting_is_never_called_node():
    def edit(p):
        p["settings"].append("node")
    assert changed(edit)


def test_the_root_path_is_refused():
    out = changed(lambda p: p["pve"].append({"path": "/", "privs": ["Sys.Audit"]}))
    assert out


def test_a_published_version_keeps_its_sha256():
    r = copy.deepcopy(REGISTRY)
    r["plugins"][0]["sha256"] = "0" * 64
    assert any("sha256 changed" in line for line in check.problems(r, REGISTRY))


def test_a_name_is_listed_once():
    r = copy.deepcopy(REGISTRY)
    r["plugins"].append(copy.deepcopy(r["plugins"][0]))
    assert any("listed twice" in line for line in check.problems(r))


def test_an_unknown_field_is_refused():
    assert changed(lambda p: p.update({"type": "plugin"}))
