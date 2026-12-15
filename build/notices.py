"""Writes third_party/DEPENDENCIES.txt: the licenses of the Go modules and Rust
crates compiled into Wren. Run it from anywhere after changing go.mod or moving
the Syrtis submodule; it reads the local module and crate caches only.
"""

import os
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "third_party" / "DEPENDENCIES.txt"
LICENSE_FILE = re.compile(r"^(licen[sc]e|copying|copyright|notice|unlicense)", re.I)


def run(*args):
    return subprocess.run(args, cwd=ROOT, check=True, capture_output=True, encoding="utf-8").stdout


def texts(folder):
    """The license files at the top of a package, by name."""
    found = []
    for p in sorted(folder.iterdir()):
        if p.is_file() and LICENSE_FILE.match(p.name):
            found.append(p)
        elif p.is_dir() and p.name.lower() in ("licenses", "license"):
            found += sorted(q for q in p.iterdir() if q.is_file())
    return [p.read_text(encoding="utf-8", errors="replace").replace("\r\n", "\n").strip() for p in found]


def go_packages():
    goroot = Path(run("go", "env", "GOROOT").strip())
    yield "Go standard library " + run("go", "env", "GOVERSION").strip(), "BSD-3-Clause", "https://go.dev", texts(goroot)
    fmt = "{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}"
    for line in sorted(set(run("go", "list", "-deps", "-f", fmt, "./cmd/wingo", "./cmd/wingo-svc").split("\n"))):
        if line:
            path, version, folder = line.split("|")
            yield f"{path} {version}", "see below", "https://" + path, texts(Path(folder))


def rust_packages():
    registry = Path(os.environ.get("CARGO_HOME", Path.home() / ".cargo")) / "registry" / "src"
    tree = run("cargo", "tree", "--manifest-path", "third_party/syrtis/Cargo.toml", "-p", "tb_core_ffi", "-e", "normal",
               "--target", "x86_64-pc-windows-msvc", "--locked", "--offline", "--prefix", "none", "-f", "{p}|{l}|{r}")
    for line in sorted({re.sub(r" \(\*\)$", "", s) for s in tree.split("\n") if s}):
        package, license_id, repo = line.split("|")
        name, version = package.split()[:2]
        if name in ("tb_core_ffi", "tokscale-core"):
            continue  # syrtis-LICENSE.txt and tokscale-core-LICENSE.txt
        git = re.search(r"\((https://[^?)]+)\?rev=\w+#(\w{7})", package)
        if git:  # checked out under cargo's git folder, by short revision
            folder = next(registry.parent.parent.glob(f"git/checkouts/*/{git[2]}*"))
            repo = git[1]
        else:
            folder = next(registry.glob(f"*/{name}-{version[1:]}"))
        yield f"{name} {version}", license_id, repo or f"https://crates.io/crates/{name}", texts(folder)


def main():
    packages = [*go_packages(), *rust_packages()]
    bodies, missing = {}, []
    for name, _, _, found in packages:
        if not found:
            missing.append(name)
        for t in found:
            bodies.setdefault(t, []).append(name)
    number = {t: i + 1 for i, t in enumerate(bodies)}
    out = ["Wren's compiled-in dependencies and their licenses.", "Written by build/notices.py; do not edit.", ""]
    for name, license_id, url, found in packages:
        refs = ", ".join(f"[{number[t]}]" for t in found) or "its package carries no license file"
        out.append(f"{name}\n    {license_id}; {url}\n    text: {refs}")
    for t, names in bodies.items():
        out += ["", "=" * 78, f"[{number[t]}] " + ", ".join(names), "=" * 78, "", t]
    OUT.write_text("\n".join(out) + "\n", encoding="utf-8", newline="\n")
    print(f"{OUT}: {len(packages)} packages, {len(bodies)} texts")
    if missing:
        print("no license file:", ", ".join(missing))


main()
