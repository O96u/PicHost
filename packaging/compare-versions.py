"""Compare on the same Linux host. Fresh containers, identical original PNGs and requests."""
import concurrent.futures
import http.cookiejar
import json
import statistics
import struct
import subprocess
import time
import urllib.request
import zlib

BASE = "http://127.0.0.1:16893"


def run(*args):
    return subprocess.check_output(args, text=True).strip()


def png(seed):
    def chunk(kind, body):
        return struct.pack(">I", len(body)) + kind + body + struct.pack(">I", zlib.crc32(kind + body) & 0xffffffff)
    w, h = 640, 480
    raw = b"".join(b"\0" + bytes(v for x in range(w)
                                for v in ((x + seed) % 256, y % 256, (x ^ y) % 256))
                   for y in range(h))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 2, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


def memory(name):
    status = run("docker", "exec", name, "cat", "/proc/1/status")
    return {line.split(":")[0]: line.split(":")[1].strip()
            for line in status.splitlines() if line.startswith(("VmRSS:", "VmHWM:", "Threads:"))}


def compare(image, version):
    name = "pichost-comparison"
    run("docker", "run", "-d", "--name", name, "-p", "127.0.0.1:16893:6892", image)
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

    def request(path, method="GET", data=None, headers=None):
        req = urllib.request.Request(BASE + path, data=data, method=method, headers=headers or {})
        with opener.open(req, timeout=60) as response:
            return response.read()

    def api(path, method="GET", data=None):
        return json.loads(request(path, method, json.dumps(data).encode() if data is not None else None,
                                  {"Content-Type": "application/json"} if data is not None else {}))

    try:
        for _ in range(60):
            try:
                health = api("/api/health")
                break
            except Exception:
                time.sleep(1)
        else:
            raise RuntimeError("service did not become healthy")
        time.sleep(5)
        before = memory(name)
        api("/api/setup", "POST", {"username": "benchuser", "password": "Benchmark-12345"})
        api("/api/settings", "PATCH", {"preserveOriginalUpload": True} if version == "v1"
            else {"compressionMode": "original", "deduplicateImages": False})
        images, upload_ms = [], []
        fixtures = [png(i) for i in range(10)]
        for i, raw in enumerate(fixtures):
            boundary = "pichost-fixture-boundary"
            body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"image\"; filename=\"bench-{i}.png\"\r\n"
                    "Content-Type: image/png\r\n\r\n").encode() + raw + f"\r\n--{boundary}--\r\n".encode()
            start = time.perf_counter()
            result = json.loads(request("/api/images/upload", "POST", body,
                                        {"Content-Type": f"multipart/form-data; boundary={boundary}"}))
            upload_ms.append((time.perf_counter() - start) * 1000)
            assert len(result["items"]) == 1, result
            item = result["items"][0]
            assert item["size"] == len(raw) and item["contentType"] == "image/png", item
            images.append(item["url"])
        def download(url):
            start = time.perf_counter()
            with urllib.request.urlopen(url, timeout=30) as response:
                assert response.read()
            return (time.perf_counter() - start) * 1000
        start = time.perf_counter()
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            latencies = list(pool.map(download, images * 10))
        elapsed = time.perf_counter() - start
        time.sleep(3)
        report = {"version": version, "health": health, "image_bytes": sum(map(len, fixtures)),
                  "idle_process_memory": before, "after_workload_process_memory": memory(name),
                  "upload_median_ms": round(statistics.median(upload_ms), 2),
                  "download_median_ms": round(statistics.median(latencies), 2),
                  "download_p95_ms": round(sorted(latencies)[94], 2),
                  "downloads_per_sec": round(len(latencies) / elapsed, 2),
                  "docker_stats": run("docker", "stats", "--no-stream", "--format", "{{.MemUsage}}", name)}
        print(json.dumps(report, ensure_ascii=False), flush=True)
    finally:
        subprocess.run(["docker", "rm", "-f", name], check=False, stdout=subprocess.DEVNULL)


if __name__ == "__main__":
    compare("pichost-v1-baseline", "v1")
    compare("pichost-v2-candidate", "v2")
