#!/usr/bin/env python3
"""Build Vire packages from the current source for one operating system."""

import argparse
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile


ROOT = Path(__file__).resolve().parents[1]
TARGETS = {
    "linux": {"amd64": "Linux-x64", "arm64": "Linux-ARM64"},
    "darwin": {"amd64": "macOS-Intel", "arm64": "macOS-Apple-Silicon"},
    "windows": {"amd64": "Windows-x64", "arm64": "Windows-ARM64"},
}


def run(*args, **kwargs):
    return subprocess.run(args, cwd=ROOT, check=True, text=True, **kwargs)


def notices(dest, env):
    module_dirs = run(
        "go", "list", "-deps",
        "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}{{end}}{{end}}",
        "./cmd/vire", env=env, capture_output=True,
    ).stdout.splitlines()
    goroot = Path(run("go", "env", "GOROOT", env=env, capture_output=True).stdout.strip())
    sections = [("Go standard library and runtime", goroot / "LICENSE")]
    for row in sorted(set(module_dirs) - {""}):
        module, directory = row.split("\t", 1)
        licenses = sorted(p for p in Path(directory).glob("LICENSE*") if p.is_file())
        if not licenses:
            raise RuntimeError(f"Missing license for dependency {module}")
        sections.extend((f"{module} ({p.name})", p) for p in licenses)
    sections.extend((p.stem, p) for p in sorted((ROOT / "internal/vire/ui").glob("*-*.txt")))
    dest.write_text("\n\n".join(f"{name}\n\n{path.read_text().strip()}" for name, path in sections) + "\n")


def package(version, system, cpu, name, dest):
    tagged = "v" + version
    env = dict(os.environ, GOOS=system, GOARCH=cpu, CGO_ENABLED="0")
    with tempfile.TemporaryDirectory(prefix="vire-package-") as temp:
        work = Path(temp)
        binary = work / ("vire.exe" if system == "windows" else "vire")
        run("go", "build", "-trimpath", "-ldflags", f"-s -w -X vire/internal/vire.version={tagged}",
            "-o", binary, "./cmd/vire", env=env)
        licenses = work / "THIRD-PARTY-NOTICES.txt"
        notices(licenses, env)
        if system == "darwin":
            run("codesign", "--force", "--sign", "-", binary)
            prefix = work / "payload/usr/local"
            (prefix / "bin").mkdir(parents=True)
            (prefix / "share/vire").mkdir(parents=True)
            shutil.copy2(binary, prefix / "bin/vire")
            shutil.copy2(licenses, prefix / "share/vire/THIRD-PARTY-NOTICES.txt")
            run("pkgbuild", "--root", work / "payload", "--identifier", "io.github.thomasmikava.vire",
                "--version", version, "--install-location", "/", dest / f"Vire-{name}.pkg")
        elif system == "windows":
            run("makensis", f"-DVERSION={version}", f"-DTARGET={cpu}", f"-DPAYLOAD={work}",
                f"-DOUTPUT={dest / f'Vire-{name}-Setup.exe'}", "scripts/windows-installer.nsi")
        if system != "windows":
            with tarfile.open(dest / f"Vire-{name}.tar.gz", "w:gz") as archive:
                archive.add(binary, arcname="vire")
                archive.add(licenses, arcname=licenses.name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--os", required=True, choices=TARGETS)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()
    if not re.fullmatch(r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", args.tag):
        parser.error("--tag must have the form v1.2.3")
    dest = args.out.resolve()
    dest.mkdir(parents=True, exist_ok=True)
    for cpu, name in TARGETS[args.os].items():
        package(args.tag[1:], args.os, cpu, name, dest)


if __name__ == "__main__":
    main()
