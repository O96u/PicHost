"""Isolated native HTTP test helpers. Never target an existing service or data directory."""
import contextlib
import concurrent.futures
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import socket
import shutil
import sqlite3
import struct
import subprocess
import time
import zlib

PASSWORD = "ci-only-admin-password"
BACKUP_PASSWORD = "ci-only-archive-password"
SETTINGS = {"compressionMode": "original", "deduplicateImages": False,
            "trashEnabled": True, "uploadRateIpMax": 1000,
            "uploadRateTokenMax": 5000, "uploadRateWindowMinutes": 1,
            "webpQuality": 73, "loginVerificationMethod": "none"}


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def png(seed):
    # Valid, deterministic, unique small original PNGs; not realistic photo sizes.
    def chunk(kind, body):
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", zlib.crc32(kind + body) & 0xffffffff)
    w, h = 96, 64
    color = struct.pack(">I", seed % (1 << 32))
    row = b"".join(bytes(((x + color[1]) % 256, color[2], color[3])) for x in range(w))
    raw = b"".join(b"\0" + row for _ in range(h))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w,h,8,2,0,0,0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND",b"")


def multipart(files, fields=()):
    boundary = "pichost-ci-fixture-boundary-4f71"
    parts = []
    for name, value in fields:
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{name}"\r\n\r\n'.encode() + str(value).encode() + b"\r\n")
    for field, name, mime, raw in files:
        parts.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{field}"; filename="{name}"\r\nContent-Type: {mime}\r\n\r\n'.encode() + raw + b"\r\n")
    return b"".join(parts) + f"--{boundary}--\r\n".encode(), "multipart/form-data; boundary=" + boundary


class HTTPFailure(RuntimeError):
    def __init__(self, status, method, path):
        super().__init__(f"{method} {path.split('?')[0]} returned HTTP {status}")
        self.status = status


class Server:
    def __init__(self, binary, data, log):
        self.binary, self.data, self.log = Path(binary).resolve(), Path(data), Path(log)
        self.proc = None
        self.cookie = ""
        self.port = None

    def start(self):
        with socket.socket() as s:
            s.bind(("127.0.0.1",0))
            self.port = s.getsockname()[1]
        # Only disposable test settings are inherited, never service credentials.
        env = {k: v for k,v in os.environ.items() if k not in ("DATA_DIR","PORT","SETUP_TOKEN","TRUSTED_PROXY_CIDRS")}
        env.update(DATA_DIR=str(self.data), PORT=str(self.port))
        with self.log.open("ab") as out:
            self.proc = subprocess.Popen([str(self.binary)], env=env, stdout=out, stderr=subprocess.STDOUT)
        try:
            for _ in range(100):
                require(self.proc.poll() is None, "server exited during startup")
                try:
                    if self.api("GET","/api/health")["status"] == "ok":
                        return
                except (OSError, HTTPFailure):
                    pass
                time.sleep(.2)
            raise RuntimeError("service startup timeout")
        except BaseException:
            self.stop()
            raise

    def stop(self, abrupt=False):
        if self.proc is None:
            return
        p,self.proc = self.proc,None
        if p.poll() is None:
            p.kill() if abrupt else p.terminate()
            try:
                p.wait(timeout=40)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()
                raise RuntimeError("service shutdown timeout")
        require(p.returncode == (-9 if abrupt else 0), f"unexpected exit: {p.returncode}")

    def raw(self, method, path, body=None, headers=None, cookie=None, expected=(200,)):
        require(path.startswith("/") and not path.startswith("//"), "only local paths allowed")
        headers = dict(headers or {})
        credential = self.cookie if cookie is None else cookie
        if credential:
            headers["Cookie"] = credential
        conn = http.client.HTTPConnection("127.0.0.1", self.port, timeout=60)
        try:
            conn.request(method,path,body,headers)
            res=conn.getresponse()
            raw=res.read()
            if res.status not in expected:
                raise HTTPFailure(res.status,method,path)
            return raw,res.getheaders()
        finally:
            conn.close()

    def api(self, method, path, obj=None, cookie=None, expected=(200,), headers=None):
        body = None if obj is None else json.dumps(obj).encode()
        h = dict(headers or {})
        if body is not None:
            h["Content-Type"]="application/json"
        raw,_=self.raw(method,path,body,h,cookie,expected)
        return json.loads(raw)

    def session(self, path, data):
        raw, headers = self.raw("POST",path,json.dumps(data).encode(),{"Content-Type":"application/json"},cookie="")
        require(json.loads(raw)["success"], "authentication failed")
        return next(v.split(";",1)[0] for k,v in headers if k.lower()=="set-cookie")

    def setup(self):
        self.cookie=self.session("/api/setup",{"username":"admin","password":PASSWORD})
        self.api("PATCH","/api/settings",SETTINGS)

    def login(self, username="admin"):
        payload={"username":username,"password":PASSWORD}
        status=self.api("GET","/api/auth/status",cookie="")
        method=(status.get("loginVerification") or {}).get("method") or "slider"
        if method=="slider":
            challenge_id, position=self.solve_slider()
            payload["captchaId"]=challenge_id
            payload["captchaPosition"]=position
        return self.session("/api/auth/login",payload)

    def solve_slider(self):
        # Isolated fixtures cannot read the puzzle answer; each failed confirm consumes the challenge.
        # The candidate generates an independent target for each challenge. The
        # former sweep spent half its attempts outside the possible target range.
        # Keep retries bounded below the isolated service's 60/minute limit.
        for position in [50] * 48:
            challenge=self.api("GET","/api/auth/captcha",cookie="")
            if "svg" in challenge:
                x=float(re.search(r'<rect x="([\d.]+)"',challenge["svg"]).group(1))
                position=round((x-4)/2.72)
                self.api("POST","/api/auth/captcha/confirm",{"id":challenge["id"],"captchaPosition":position},cookie="")
                return challenge["id"], position
            try:
                self.api("POST","/api/auth/captcha/confirm",{"id":challenge["id"],"captchaPosition":position},cookie="")
                return challenge["id"], position
            except HTTPFailure as error:
                if error.status!=400:
                    raise
        raise RuntimeError("slider fixture login failed")

    def create_user(self):
        self.api("POST","/api/admin/users",{"username":"member","password":PASSWORD,"role":"user","quotaBytes":104857600})

    def upload(self, seeds, cookie=None, tags=()):
        originals={f"fixture-{n:08d}.png":png(n) for n in seeds}
        data,ctype=multipart([("image",name,"image/png",raw) for name,raw in originals.items()],
                             [("tagNames",json.dumps(list(tags)))])
        for attempt in range(180):
            try:
                raw,_=self.raw("POST","/api/images/upload",data,{"Content-Type":ctype},cookie)
                result=json.loads(raw)
                require(not result["errors"] and len(result["items"])==len(originals),"partial upload")
                return {v["key"]:sha(originals[v["originalName"]]) for v in result["items"]},attempt
            except HTTPFailure as e:
                if e.status!=429:
                    raise
                time.sleep(1)
        raise RuntimeError("upload throttling retry budget exhausted")

    def seed(self, count, start=0, cookie=None, tags=()):
        batches=[range(i,min(i+10,start+count)) for i in range(start,start+count,10)]
        images={};throttled=0
        with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
            for result,retries in pool.map(lambda batch:self.upload(batch,cookie,tags),batches):
                require(not images.keys() & result.keys(),"duplicate returned key")
                images.update(result);throttled+=retries
        require(len(images)==count,"seed count mismatch")
        return images,throttled

    def job(self, endpoint, payload=None, archive=None, expected="done"):
        if archive is None:
            result=self.api("POST",endpoint,payload or {})
        else:
            data,ctype=multipart([("file","fixture.phost.tar.gz","application/gzip",archive)],[("conflictMode","skip")])
            raw,_=self.raw("POST",endpoint,data,{"Content-Type":ctype})
            result=json.loads(raw)
        job=result["job"]
        for _ in range(1800):
            job=self.api("GET","/api/admin/backup/jobs/"+job["id"])["job"]
            if job["status"] in ("done","failed"):
                require(job["status"]==expected,"backup job returned "+str(job["status"])+": "+str(job.get("error")))
                return job
            time.sleep(.5)
        raise RuntimeError("backup job timeout")

    def download(self, job):
        return self.raw("GET","/api/admin/backup/jobs/"+job["id"]+"/download")[0]

    def memory(self):
        require(self.proc is not None and self.proc.poll() is None,"server exited during load")
        lines=Path(f"/proc/{self.proc.pid}/status").read_text().splitlines()
        values={k:int(next(s.split()[1] for s in lines if s.startswith(k+":"))) for k in ("VmRSS","VmHWM","Threads")}
        stat=Path(f"/proc/{self.proc.pid}/stat").read_text().rsplit(")",1)[1].split()
        values["cpu_seconds"]=round((int(stat[11])+int(stat[12]))/os.sysconf("SC_CLK_TCK"),4)
        values["disk_free_bytes"]=shutil.disk_usage(self.data).free
        return values


def verify_files(data, expected):
    db=sqlite3.connect(str(Path(data)/"pichost-v2.db"))
    with contextlib.closing(db):
        require(db.execute("PRAGMA integrity_check").fetchall()==[("ok",)],"SQLite integrity failure")
        require(not db.execute("PRAGMA foreign_key_check").fetchall(),"foreign key failure")
        rows=dict(db.execute("SELECT image_key,sha256 FROM image_details"))
        require(rows==expected,"image index/hash mismatch")
        require(db.execute("SELECT COUNT(*) FROM images").fetchone()[0]==len(expected),"image count mismatch")
        require(db.execute("SELECT COUNT(*) FROM local_file_journal").fetchone()[0]==0,"unfinished file journal")
    actual={p.relative_to(data).as_posix() for p in (Path(data)/"images").rglob("*") if p.is_file()}
    require(actual==set(expected),"missing or orphaned originals")
    for key,digest in expected.items():
        require(sha((Path(data)/key).read_bytes())==digest,"original SHA256 mismatch: "+key)


def save_report(path, report):
    path=Path(path)
    path.parent.mkdir(parents=True,exist_ok=True)
    path.write_text(json.dumps(report,ensure_ascii=False,indent=2)+"\n")
    print(json.dumps(report,ensure_ascii=False),flush=True)
