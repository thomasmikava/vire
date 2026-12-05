#!/usr/bin/env python3
"""Build Vire packages from the current source for one operating system."""

import argparse
from dataclasses import dataclass
import hashlib
import json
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


@dataclass(frozen=True)
class MacSigning:
    application: str
    installer: str
    notary_profile: str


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


def notarize(package_path, profile):
    response = run(
        "xcrun", "notarytool", "submit", package_path, "--keychain-profile", profile,
        "--wait", "--timeout", "30m", "--output-format", "json", capture_output=True,
    )
    result = json.loads(response.stdout)
    if result.get("status") != "Accepted":
        raise RuntimeError(f"Apple notarization returned {result.get('status')}: {result.get('id')}")
    run("xcrun", "stapler", "staple", package_path)
    run("xcrun", "stapler", "validate", package_path)
    run("spctl", "--assess", "--type", "install", package_path)


def binary_archive(path, binary, licenses):
    with tarfile.open(path, "w:gz") as archive:
        archive.add(binary, arcname="vire")
        archive.add(licenses, arcname=licenses.name)


def mac_package(version, name, binary, licenses, work, dest, signing):
    signing_options = (
        ["--options", "runtime", "--timestamp", "--sign", signing.application]
        if signing else ["--sign", "-"]
    )
    run("codesign", "--force", *signing_options, binary)
    run("codesign", "--verify", "--strict", binary)
    prefix = work / "payload/usr/local"
    (prefix / "bin").mkdir(parents=True)
    (prefix / "share/vire").mkdir(parents=True)
    shutil.copy2(binary, prefix / "bin/vire")
    shutil.copy2(licenses, prefix / "share/vire/THIRD-PARTY-NOTICES.txt")
    package_path = work / f"Vire-{name}.pkg"
    installer_options = ["--sign", signing.installer, "--timestamp"] if signing else []
    run("pkgbuild", "--root", work / "payload", "--identifier", "io.github.thomasmikava.vire",
        "--version", version, "--install-location", "/", *installer_options, package_path)
    if signing:
        notarize(package_path, signing.notary_profile)
    shutil.copy2(package_path, dest / package_path.name)


def package(version, system, cpu, name, dest, mac_signing):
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
            mac_package(version, name, binary, licenses, work, dest, mac_signing)
        elif system == "windows":
            run("makensis", f"-DVERSION={version}", f"-DTARGET={cpu}", f"-DPAYLOAD={work}",
                f"-DOUTPUT={dest / f'Vire-{name}-Setup.exe'}", "scripts/windows-installer.nsi")
        if system != "windows":
            binary_archive(dest / f"Vire-{name}.tar.gz", binary, licenses)


def sign_mac_archives(version, source, dest, signing):
    manifest = (source / "SHA256SUMS").read_text().splitlines()
    checksums = {name.lstrip("*"): digest for digest, name in (line.split(maxsplit=1) for line in manifest)}
    for name in TARGETS["darwin"].values():
        path = source / f"Vire-{name}.tar.gz"
        with path.open("rb") as stream:
            if hashlib.file_digest(stream, "sha256").hexdigest() != checksums.get(path.name):
                raise ValueError(f"{path.name} does not match the release checksums")
        with tempfile.TemporaryDirectory(prefix="vire-sign-") as temp:
            work = Path(temp)
            binary, licenses = work / "vire", work / "THIRD-PARTY-NOTICES.txt"
            with tarfile.open(path) as archive:
                for target in (binary, licenses):
                    member = archive.getmember(target.name)
                    if not member.isfile():
                        raise ValueError(f"{path.name} contains an invalid {target.name} entry")
                    with archive.extractfile(member) as content, target.open("wb") as stream:
                        shutil.copyfileobj(content, stream)
            binary.chmod(0o755)
            mac_package(version, name, binary, licenses, work, dest, signing)
            binary_archive(dest / path.name, binary, licenses)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--os", required=True, choices=TARGETS)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--developer-id-application", help="Developer ID Application identity in Keychain")
    parser.add_argument("--developer-id-installer", help="Developer ID Installer identity in Keychain")
    parser.add_argument("--notary-profile", help="notarytool profile in Keychain")
    parser.add_argument("--mac-archives", type=Path, help="directory with the draft Mac archives and SHA256SUMS")
    args = parser.parse_args()
    if not re.fullmatch(r"v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)", args.tag):
        parser.error("--tag must have the form v1.2.3")
    signing = (args.developer_id_application, args.developer_id_installer, args.notary_profile)
    if any(signing) and (args.os != "darwin" or not all(signing)):
        parser.error("macOS signing requires both Developer ID identities and a notarytool profile")
    mac_signing = MacSigning(*signing) if all(signing) else None
    if args.mac_archives and not mac_signing:
        parser.error("--mac-archives requires macOS signing")
    dest = args.out.resolve()
    if args.mac_archives and args.mac_archives.resolve() == dest:
        parser.error("use a separate output directory for signed downloads")
    dest.mkdir(parents=True, exist_ok=True)
    if args.mac_archives:
        sign_mac_archives(args.tag[1:], args.mac_archives, dest, mac_signing)
    else:
        for cpu, name in TARGETS[args.os].items():
            package(args.tag[1:], args.os, cpu, name, dest, mac_signing)


if __name__ == "__main__":
    main()
