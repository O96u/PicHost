#!/usr/bin/env python3
"""Check actual fnpack output against the native executable and app metadata."""
import hashlib
import io
import json
import pathlib
import struct
import sys
import tarfile

fpk, arch, platform, version, binary, description, changelog = sys.argv[1:]
assert description.strip() and len(description.splitlines()) == 1
assert changelog.strip() and len(changelog.splitlines()) == 1
with tarfile.open(fpk, "r:gz") as outer:
    members = {m.name.lstrip("./"): m for m in outer.getmembers()}
    def read(name):
        return outer.extractfile(members[name]).read()
    for name in ("manifest", "app.tgz", "ICON.PNG", "ICON_256.PNG",
                 "cmd/main", "config/privilege", "config/resource"):
        assert name in members, f"missing FPK entry: {name}"
    fields = {k.strip(): v.strip() for k, v in
              (line.split("=", 1) for line in read("manifest").decode().splitlines() if "=" in line)}
    expected = {"appname": "pichost", "display_name": "PicHost图床",
                "desktop_applaunchname": "pichost.Application", "service_port": "6892",
                "platform": platform, "version": version, "desc": description, "changelog": changelog}
    for k, v in expected.items():
        assert fields.get(k) == v, f"{k}: {fields.get(k)!r} != {v!r}"
    privilege = json.loads(read("config/privilege"))
    assert privilege["username"] == privilege["groupname"] == "pichost"
    assert privilege["defaults"]["run-as"] == "package"
    assert json.loads(read("config/resource")) == {}
    assert members["cmd/main"].mode & 0o111
    app = read("app.tgz")
    assert hashlib.md5(app).hexdigest() == fields["checksum"], "payload checksum mismatch"
    with tarfile.open(fileobj=io.BytesIO(app), mode="r:gz") as inner:
        payload = {m.name.lstrip("./"): m for m in inner.getmembers()}
        member = payload["bin/pichost"]
        assert member.isfile() and member.mode & 0o111
        data = inner.extractfile(member).read()
        assert data[:6] == b"\x7fELF\x02\x01"
        assert struct.unpack("<H", data[18:20])[0] == {"amd64": 62, "arm64": 183}[arch]
        assert hashlib.sha256(data).digest() == hashlib.sha256(pathlib.Path(binary).read_bytes()).digest()
        desktop = json.load(inner.extractfile(payload["ui/config"]))[".url"]["pichost.Application"]
        assert desktop["title"] == "PicHost图床" and str(desktop["port"]) == "6892"
        assert not any(pathlib.PurePosixPath(name).name in {"docker-compose.yml", "compose.yaml", "Dockerfile"} for name in payload)
print("FPK native payload, app metadata, description, changelog, permissions and checksums verified.")
