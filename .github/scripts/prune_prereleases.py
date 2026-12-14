#!/usr/bin/env python3
"""Retain newest previews per channel; remove previews of a published stable core."""
import json
import os
import re
import subprocess
import sys

PATTERN = re.compile(r"^v(\d+)\.(\d+)\.(\d+)-(beta|rc)\.(\d+)$")
STABLE = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")

def version(tag):
    m = PATTERN.fullmatch(tag)
    if not m:
        return None
    major, minor, patch, kind, serial = m.groups()
    return (int(major), int(minor), int(patch), kind, int(serial))

def obsolete(current, tags, releases):
    if not current.startswith("v2."):
        raise ValueError("only PicHost v2 releases may prune previews")
    v = version(current)
    if not v:
        stable = STABLE.fullmatch(current)
        if not stable:
            raise ValueError("expected a stable, beta or rc tag")
        core = tuple(map(int, stable.groups()))
        published = releases.get(current)
        if not published or published["prerelease"] or published["draft"]:
            raise ValueError("new stable release is not published")
        return sorted(tag for tag in tags | set(releases)
                      if (old := version(tag)) and old[:3] == core
                      and (tag not in releases or
                           (releases[tag]["prerelease"] and not releases[tag]["draft"])))
    published = releases.get(current)
    if not published or not published["prerelease"] or published["draft"]:
        raise ValueError("new prerelease is not published")
    # Do not touch another maintenance line, other preview channel, stable
    # release, draft, or any version newer than the just-published version.
    return sorted(tag for tag in tags | set(releases)
                  if (old := version(tag)) and old[:2] == v[:2]
                  and old[3] == v[3] and (old[2], old[4]) < (v[2], v[4])
                  and (tag not in releases or
                       (releases[tag]["prerelease"] and not releases[tag]["draft"])))

def gh(*args):
    return subprocess.check_output(["gh", *args], text=True)

def pages(endpoint):
    return [item for page in json.loads(gh("api", "--paginate", "--slurp", endpoint)) for item in page]

def main():
    repo = os.environ["GITHUB_REPOSITORY"]
    current = os.environ["TAG"]
    if not version(current) and not STABLE.fullmatch(current):
        raise ValueError("invalid release tag")
    releases = {r["tag_name"]: r for r in pages(f"repos/{repo}/releases?per_page=100")}
    tags = {r["name"] for r in pages(f"repos/{repo}/tags?per_page=100")}
    for tag in obsolete(current, tags, releases):
        print(f"Removing superseded prerelease {tag}", flush=True)
        # Release first, then its tag; if a release deletion fails, retain tag.
        if tag in releases:
            gh("api", "--method", "DELETE", f"repos/{repo}/releases/{releases[tag]['id']}")
        if tag in tags:
            gh("api", "--method", "DELETE", f"repos/{repo}/git/refs/tags/{tag}")
    print("Prerelease retention complete", flush=True)

if __name__ == "__main__":
    main()
