#!/usr/bin/env python3
"""Check actual fnpack output against the native executable and app metadata."""
import hashlib
import io
import json
import pathlib
import struct
import sys
import tarfile

fpk, arch, platform, version, binary, description, changelog, icons = sys.argv[1:]
assert description.strip() and len(description.splitlines()) == 1
assert changelog.strip() and len(changelog.splitlines()) == 1
with tarfile.open(fpk, "r:gz") as outer:
    members = {m.name.lstrip("./"): m for m in outer.getmembers()}
    def read(name):
        return outer.extractfile(members[name]).read()
    for name in ("manifest", "app.tgz", "ICON.PNG", "ICON_256.PNG",
                 "cmd/main", "config/privilege", "config/resource"):
        assert name in members, f"missing FPK entry: {name}"
    for hook in ("install_init", "install_callback", "config_init", "config_callback",
                 "upgrade_init", "upgrade_callback", "uninstall_init", "uninstall_callback"):
        member = members["cmd/" + hook]
        assert member.isfile() and member.mode & 0o111, hook
    assert members["cmd/lifecycle.py"].isfile()
    for wizard in ("install", "config", "uninstall"):
        steps = json.loads(read("wizard/" + wizard))
        items = [item for step in steps for item in step["items"]]
        field = "wizard_delete_data" if wizard == "uninstall" else "wizard_admin_port"
        item = next(item for item in items if item.get("field") == field)
        assert item["initValue"] == ("no" if wizard == "uninstall" else "6892")
        if wizard == "config":
            fields = {i.get("field"): i for i in items}
            assert fields["wizard_recovery_operation"]["initValue"] == "none"
            assert {option["value"] for option in fields["wizard_recovery_operation"]["options"]} == {"none","admin","login","domains"}
            for key in ("wizard_recovery_new_password", "wizard_recovery_repeat_password"):
                assert fields[key]["type"] == "password" and "initValue" not in fields[key]
        if wizard == "install":
            fields = {i.get("field"): i for i in items}
            assert fields["wizard_admin_username"]["initValue"] == "admin"
            registration = fields["wizard_allow_registration"]
            assert registration["type"] == "radio" and registration["initValue"] == "no"
            assert {option["value"] for option in registration["options"]} == {"yes", "no"}
            assert not any("domain" in key.lower() for key in fields if key)
            assert any("域名与反代" in i.get("helpText", "") for i in items)
            for key in ("wizard_admin_password", "wizard_admin_password_confirm"):
                assert fields[key]["type"] == "password" and "initValue" not in fields[key]
    for name, size in (("ICON.PNG",64), ("ICON_256.PNG",256)):
        icon = read(name)
        assert icon == (pathlib.Path(icons) / name).read_bytes()
        assert icon[:8] == b"\x89PNG\r\n\x1a\n"
        assert struct.unpack(">II", icon[16:24]) == (size,size) and icon[25] == 6
    fields = {k.strip(): v.strip() for k, v in
              (line.split("=", 1) for line in read("manifest").decode().splitlines() if "=" in line)}
    expected = {"appname": "pichost", "display_name": "PicHost图床",
                "desktop_applaunchname": "pichost.Application", "service_port": "6892", "checkport": "false",
                "platform": platform, "version": version, "desc": description, "changelog": changelog,
                "install_type": "", "maintainer": "muxui", "distributor": "muxui",
                "maintainer_url": "https://muxui.com/projects/pichost",
                "distributor_url": "https://muxui.com/projects/pichost"}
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
        for name, src in (("icon_64.png","ICON.PNG"), ("icon_256.png","ICON_256.PNG")):
            assert inner.extractfile(payload["ui/images/" + name]).read() == read(src)
        desktop = json.load(inner.extractfile(payload["ui/config"]))[".url"]["pichost.Application"]
        assert desktop["title"] == "PicHost图床" and str(desktop["port"]) == "6892"
        assert not any(pathlib.PurePosixPath(name).name in {"docker-compose.yml", "compose.yaml", "Dockerfile"} for name in payload)
print("FPK native payload, app metadata, description, changelog, icons, wizards, permissions and checksums verified.")
