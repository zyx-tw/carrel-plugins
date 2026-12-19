"""Check registry.json the way Carrel reads it, and each archive it lists.

    uv run --with jsonschema registry/check.py [--base REF] [--offline]

1. The file follows registry.schema.json, and each name is listed once.
2. No plugin asks for a privilege Carrel refuses, and every {placeholder} in a
   path is one of its settings or {node}.
3. With --base, a version listed there keeps its sha256 here: a published
   archive never changes.
4. Unless --offline, each archive downloads, matches its sha256, and passes
   carrel-plugin-check with the name and version listed.
"""

import argparse
import hashlib
import json
import re
import subprocess
import sys
import tempfile
import urllib.request
from pathlib import Path

import jsonschema

HERE = Path(__file__).resolve().parent
SDK = HERE.parent / "sdk"
# What a plugin may never hold: power stays with Carrel, and no plugin may
# grant itself or anyone else more.
FORBIDDEN = {"VM.PowerMgmt", "Sys.Modify", "Permissions.Modify", "User.Modify", "Realm.Allocate", "Realm.AllocateUser"}
PLACEHOLDER = re.compile(r"\{([^}]*)\}")


def problems(registry, base=None):
    out = []
    schema = json.loads((HERE / "registry.schema.json").read_text())
    for error in jsonschema.Draft202012Validator(schema).iter_errors(registry):
        out.append(f"{'/'.join(map(str, error.absolute_path)) or 'registry'}: {error.message}")
    if out:
        return out
    seen = set()
    for p in registry["plugins"]:
        name = p["name"]
        if name in seen:
            out.append(f"{name}: listed twice")
        seen.add(name)
        for grant in p["pve"]:
            for priv in sorted(set(grant["privs"]) & FORBIDDEN):
                out.append(f"{name}: {grant['path']} asks for {priv}, which Carrel refuses")
            for word in PLACEHOLDER.findall(grant["path"]):
                if word != "node" and word not in p["settings"]:
                    out.append(f"{name}: {grant['path']} names {{{word}}}, which is not one of its settings")
    for old in (base or {}).get("plugins", []):
        new = next((p for p in registry["plugins"] if p["name"] == old["name"]), None)
        if new and new["version"] == old["version"] and new["sha256"] != old["sha256"]:
            out.append(f"{old['name']} {old['version']}: its sha256 changed; publish a new version instead")
    return out


def check_archive(p, work):
    path = Path(work, p["name"] + ".tar.gz")
    with urllib.request.urlopen(p["url"], timeout=120) as response:
        path.write_bytes(response.read())
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    if digest != p["sha256"]:
        return [f"{p['name']}: {p['url']} has sha256 {digest}, not {p['sha256']}"]
    done = subprocess.run(
        ["go", "run", "./cmd/carrel-plugin-check", "-archive", str(path), "-name", p["name"], "-version", p["version"],
         "-sha256", p["sha256"]],
        cwd=SDK, capture_output=True, text=True, check=False,
    )
    if done.returncode == 2:
        return [f"{p['name']}: {done.stderr.strip()}"]
    report = json.loads(done.stdout)
    return [f"{p['name']}: {problem}" for problem in report["problems"]]


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base", help="a git ref whose registry.json was published before")
    parser.add_argument("--offline", action="store_true", help="skip the downloads")
    args = parser.parse_args()
    registry = json.loads((HERE / "registry.json").read_text())
    base = None
    if args.base:
        shown = subprocess.run(["git", "show", f"{args.base}:registry/registry.json"], capture_output=True, text=True, check=False)
        base = json.loads(shown.stdout) if shown.returncode == 0 else None
    out = problems(registry, base)
    if not out and not args.offline:
        with tempfile.TemporaryDirectory() as work:
            for p in registry["plugins"]:
                out += check_archive(p, work)
    for line in out:
        print(line)
    if out:
        sys.exit(1)
    print(f"{len(registry['plugins'])} plugins: ok")


if __name__ == "__main__":
    main()
