"""Mixed sustained load against a fresh native service."""
import argparse
import collections
import concurrent.futures
import random
import tempfile
import threading
import time
from pathlib import Path
from common import Server, require, sha, verify_files, save_report

PROFILES={"smoke":(1000,10,60),"basic":(1000,10,300),"medium":(10000,50,900),
          "high":(50000,100,1800),"soak":(10000,50,3600)}


def run(binary,profile,out):
    count,workers,seconds=PROFILES[profile]
    report={"profile":profile,"seed_images":count,"concurrency":workers,"duration_target_s":seconds,"status":"failed"}
    out.mkdir(parents=True,exist_ok=True)
    try:
        with tempfile.TemporaryDirectory(prefix="pichost-stress-") as tmp:
            data=Path(tmp)/"data"
            server=Server(binary,data,out/"server.log")
            server.start()
            try:
                server.setup()
                server.api("POST","/api/tags",{"name":"stress"})
                images,throttled=server.seed(count,tags=("stress",))
                keys=list(images)
                report["seed_throttled"]=throttled
                for key in keys[:min(20,len(keys))]:
                    require(sha(server.raw("GET","/"+key)[0])==images[key],"warmup original mismatch")
                    server.raw("GET","/thumb/"+key)
                report["disk_bytes_before_load"]=sum(p.stat().st_size for p in data.rglob("*") if p.is_file())
                samples=[]; results=collections.defaultdict(list); counts=collections.Counter(); errors=[]
                lock=threading.Lock(); end=threading.Event()
                start=time.monotonic();deadline=start+seconds

                def worker(index):
                    rng=random.Random(index)
                    # Two mutation workers, remaining workers read. Readers never select transient keys.
                    i=0
                    while not end.is_set() and time.monotonic()<deadline:
                        key=rng.choice(keys); op="mutation" if index<2 else ("original","thumbnail","gallery","search")[i%4]
                        t=time.monotonic()
                        try:
                            if op=="mutation":
                                transient,retries=server.upload([1000000+index*100000+i])
                                k=next(iter(transient))
                                require(sha(server.raw("GET","/"+k)[0])==transient[k],"transient hash mismatch")
                                require(server.api("DELETE","/api/images",{"key":k})["success"],"trash failed")
                                require(server.api("POST","/api/images/trash/restore",{"key":k})["success"],"restore failed")
                                require(server.api("DELETE","/api/images",{"key":k})["success"],"trash failed")
                                require(server.api("DELETE","/api/images/trash",{"key":k})["success"],"purge failed")
                                with lock: counts["upload_429_retries"]+=retries
                            elif op=="original":
                                require(sha(server.raw("GET","/"+key)[0])==images[key],"original hash mismatch")
                            elif op=="thumbnail":
                                raw,_=server.raw("GET","/thumb/"+key)
                                require(len(raw)>0,"empty thumbnail")
                            elif op=="gallery":
                                require(server.api("GET","/api/images?limit=30&page=1")["total"]>=count,"gallery lost images")
                            else:
                                require(server.api("GET","/api/images/search?q=fixture&limit=30")["total"]>=count,"search lost images")
                            elapsed=(time.monotonic()-t)*1000
                            with lock:
                                counts[op]+=1
                                # Keep bounded sample storage for long runs.
                                if len(results[op])<200000: results[op].append(elapsed)
                        except Exception as e:
                            with lock: errors.append(f"{op}: {e}")
                            end.set()
                            return
                        i+=1
                        end.wait(.8 if op=="mutation" else .05)

                with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
                    futures=[pool.submit(worker,i) for i in range(workers)]
                    try:
                        while not end.is_set() and time.monotonic()<deadline:
                            samples.append({"elapsed_s":round(time.monotonic()-start,2),**server.memory()})
                            server.api("GET","/api/health")
                            end.wait(min(5,max(0,deadline-time.monotonic())))
                    finally:
                        end.set()
                        for f in futures: f.result()
                final_sample={"elapsed_s":round(time.monotonic()-start,2),**server.memory()}
                samples.append(final_sample)
                for previous,current in zip(samples,samples[1:]):
                    interval=current["elapsed_s"]-previous["elapsed_s"]
                    if interval>0: current["cpu_percent_one_core"]=round(100*(current["cpu_seconds"]-previous["cpu_seconds"])/interval,2)
                report["peak_rss_kib"]=max(sample["VmRSS"] for sample in samples)
                report["disk_bytes_after_load"]=sum(p.stat().st_size for p in data.rglob("*") if p.is_file())
                report.update(elapsed_s=round(time.monotonic()-start,2),counts=dict(counts),errors=errors,memory_samples=samples)
                report["latency_ms"]={}
                for op,values in results.items():
                    values.sort()
                    report["latency_ms"][op]={f"p{p}":round(values[min(len(values)-1,int(len(values)*p/100))],2) for p in (50,95,99)}
                require(not errors,"mixed workload failed")
                require(all(counts[op]>0 for op in ("mutation","original","thumbnail","gallery","search")),"missing workload category")
                # Verify crash recovery after completed requests, then a graceful restart.
                server.stop(abrupt=True)
                server.start()
                require(server.api("GET","/api/images/count")["total"]==count,"restart count mismatch")
                server.stop()
                verify_files(data,images)
                require(not list((data/"staging").iterdir()),"staging files remain")
                report["verified_originals"]=len(images)
                report["status"]="passed"
            finally:
                if server.proc is not None: server.stop()
    finally:
        save_report(out/"report.json",report)


if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("--binary",required=True)
    p.add_argument("--profile",choices=PROFILES,default="smoke")
    p.add_argument("--output",type=Path,required=True)
    args=p.parse_args()
    run(args.binary,args.profile,args.output)
