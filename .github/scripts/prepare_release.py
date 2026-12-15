#!/usr/bin/env python3
"""Select public artifacts and generate version-specific quick download links."""
import re
import shutil
import sys
from pathlib import Path

TAG = re.compile(r"v2\.[0-9]+\.[0-9]+(?:-(?:beta|rc)\.[1-9][0-9]{0,2})?")
REPO = re.compile(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+")


def public_assets(tag):
    if not TAG.fullmatch(tag):
        raise ValueError("invalid release tag")
    version = tag[1:]
    assets = [
        ("飞牛 fnOS · x86_64", f"pichost_{version}_x86_64.fpk"),
        ("飞牛 fnOS · ARM64", f"pichost_{version}_arm64.fpk"),
        ("FPK SHA256 校验", "FPK-SHA256SUMS"),
    ]
    if "-" not in tag:
        assets.extend([
            ("Linux · AMD64", f"pichost-{version}-linux-amd64.tar.gz"),
            ("Linux · ARM64", f"pichost-{version}-linux-arm64.tar.gz"),
            ("Linux SHA256 校验", "SHA256SUMS"),
        ])
    return assets


def release_notes(tag, repo, original):
    if not REPO.fullmatch(repo):
        raise ValueError("invalid repository")
    if not original.strip():
        raise ValueError("missing release notes")
    assets = public_assets(tag)
    root = f"https://github.com/{repo}/releases/download/{tag}/"
    lines = ["## 快捷下载", "", "| 平台 | 下载 |", "| --- | --- |"]
    lines.extend(f"| {label} | [下载]({root}{name}) |" for label, name in assets)
    if "-" in tag:
        lines.extend(["", "> Beta / RC 仅提供飞牛签名 FPK，不更新 Docker 镜像。请先备份数据再测试。"])
    else:
        lines.extend(["", "> Docker 正式版本镜像在 Release 公开后由独立工作流发布；以 Docker Hub 实际发布状态为准。"])
    return original.rstrip() + "\n\n" + "\n".join(lines) + "\n"


def prepare(tag, source, notes, destination, output, repo):
    selected = public_assets(tag)
    for _, name in selected:
        path = source / name
        if not path.is_file() or path.stat().st_size == 0:
            raise ValueError(f"missing or empty release asset: {name}")
    content = release_notes(tag, repo, notes.read_text(encoding="utf-8"))
    destination.mkdir(parents=True, exist_ok=False)
    for _, name in selected:
        shutil.copy2(source / name, destination / name)
    output.write_text(content, encoding="utf-8")


if __name__ == "__main__":
    tag, source, notes, destination, output, repo = sys.argv[1:]
    prepare(tag, Path(source), Path(notes), Path(destination), Path(output), repo)
