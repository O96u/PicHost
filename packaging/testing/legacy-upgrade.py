"""Build real fixtures using the historical application; disposable Docker volumes only."""
import json
import os
from contextlib import contextmanager
import subprocess
import tempfile
import time
from pathlib import Path
from urllib.parse import urlsplit
from common import Server, PASSWORD, multipart, png, require, sha, save_report

PORT=16894
OLD="pichost-legacy-fixture"
NEW="pichost-legacy-candidate"
NAME="pichost-upgrade-validation"
VOLUME="pichost-upgrade-validation-current"
IMPORT="pichost-upgrade-validation-import"


def docker(*args):
    return subprocess.check_output(["docker",*args],text=True).strip()


def client():
    server=Server("/unused",Path("."),Path("."))
    server.port=PORT
    for _ in range(120):
        try:
            server.api("GET","/api/health")
            return server
        except (OSError,RuntimeError):
            time.sleep(.5)
    raise RuntimeError("service startup failed")


def remove_container(out):
    with (out/"container.log").open("a") as log:
        subprocess.run(["docker","logs",NAME],stdout=log,stderr=log,check=False)
    subprocess.run(["docker","rm","-f",NAME],check=False,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)


@contextmanager
def fixture_directory(out):
    with tempfile.TemporaryDirectory(prefix="pichost-legacy-fixture-") as tmp:
        root=Path(tmp)
        try:
            yield root
        finally:
            # Stop the old root-owned fixture before returning its files to the runner.
            # Scope privileged cleanup to this freshly created temporary directory only.
            remove_container(out)
            old=root/"data"
            if old.exists():
                subprocess.run(["sudo","chown","-R","--no-dereference",f"{os.getuid()}:{os.getgid()}",str(old)],check=True)


def run():
    out=Path("legacy-upgrade-results");out.mkdir(exist_ok=True)
    report={"status":"failed","source_release":"v1.4.5","checks":{}}
    try:
        with fixture_directory(out) as root:
            old=root/"data";old.mkdir(mode=0o755)
            docker("volume","create",VOLUME);docker("volume","create",IMPORT)
            docker("run","-d","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{old}:/data",OLD)
            a=client();a.cookie=a.session("/api/setup",{"username":"admin","password":PASSWORD})
            a.api("PATCH","/api/settings",{"preserveOriginalUpload":True})
            token=a.api("POST","/api/user/api-token/regenerate",{})["apiUploadToken"]
            images={}
            for i in range(5):
                data=png(i)
                body,ctype=multipart([("image",f"legacy-{i}.png","image/png",data)])
                raw,_=a.raw("POST","/api/images/upload",body,{"Content-Type":ctype})
                item=json.loads(raw)["items"][0]
                path=urlsplit(item["url"]).path
                require(sha(a.raw("GET",path,cookie="")[0])==sha(data),"legacy HTTP image bytes differ")
                images[path]=sha(data)
            j=a.job("/api/admin/backup/export")
            archive=a.download(j)
            require(len(archive)>0,"old backup empty")
            archive_path=root/"old.phost.tar.gz";archive_path.write_bytes(archive)
            docker("stop",NAME);remove_container(out)
            # Simulate a private legacy NAS directory without granting the new
            # service UID or broadening permissions. Only the test runner reads
            # the original via sudo; the application must preserve ownership.
            subprocess.run(["sudo","chown","0:0",str(old)],check=True)
            subprocess.run(["sudo","chmod","0700",str(old)],check=True)
            before=subprocess.check_output(["sudo","sha256sum",str(old/"pichost.db")],text=True).split()[0]
            original_stat=subprocess.check_output(["sudo","stat","-c","%u:%g:%a",str(old),str(old/"pichost.db")],text=True)
            report["checks"]["real_old_fixture"]=True
            docker("run","-d","--cap-drop","ALL","--cap-add","DAC_OVERRIDE","--cap-add","FOWNER","--security-opt","no-new-privileges","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{old}:/legacy:ro","-v",f"{VOLUME}:/data","-e","LEGACY_DATA_DIR=/legacy",NEW)
            b=client()
            require(b.api("GET","/api/auth/status")["initialized"],"upgraded service uninitialized")
            b.cookie=b.login()
            require(b.api("GET","/api/images/count")["total"]==len(images),"upgraded index count mismatch")
            for path,digest in images.items():
                require(sha(b.raw("GET",path,cookie="")[0])==digest,"legacy URL broke")
            body,ctype=multipart([("image","token.png","image/png",png(100))])
            raw,_=b.raw("POST","/api/images/upload",body,{"Content-Type":ctype,"Auth-Token":token},cookie="")
            require(len(json.loads(raw)["items"])==1,"legacy upload token did not work")
            body,ctype=multipart([("image","easyimage.png","image/png",png(101))],[("token",token)])
            raw,_=b.raw("POST","/api/index.php",body,{"Content-Type":ctype},cookie="")
            easy=json.loads(raw)
            require(easy["code"]==200 and easy["result"]=="success","legacy personal token rejected by EasyImage endpoint")
            require(sha(b.raw("GET",urlsplit(easy["url"]).path,cookie="")[0])==sha(png(101)),"EasyImage image link failed")
            report["checks"]["direct_upgrade_accounts_links_token"]=True
            report["checks"]["migrated_token_easyimage_upload"]=True
            docker("restart",NAME);b=client();b.cookie=b.login()
            require(b.api("GET","/api/images/count")["total"]==len(images)+2,"restart repeated migration")
            docker("stop",NAME);remove_container(out)
            require(subprocess.check_output(["sudo","sha256sum",str(old/"pichost.db")],text=True).split()[0]==before,"source database modified")
            report["checks"]["repeat_start_and_source_preserved"]=True
            docker("run","--rm","-v",f"{archive_path}:/legacy.phost.tar.gz:ro","-v",f"{IMPORT}:/data",NEW,
                   "import-legacy","/legacy.phost.tar.gz","/data/imported")
            docker("run","-d","--cap-drop","ALL","--cap-add","DAC_OVERRIDE","--cap-add","FOWNER","--security-opt","no-new-privileges","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{IMPORT}:/data","-e","DATA_DIR=/data/imported",NEW)
            c=client();c.cookie=c.login()
            require(c.api("GET","/api/images/count")["total"]==len(images),"historical archive count mismatch")
            for path,digest in images.items():
                require(sha(c.raw("GET",path,cookie="")[0])==digest,"historical archive URL broke")
            report["checks"]["real_old_archive_import"]=True
            docker("stop",NAME);remove_container(out)
            # Upgrade the same original mount without chown or permission relaxation.
            docker("run","-d","--cap-drop","ALL","--cap-add","DAC_OVERRIDE","--cap-add","FOWNER","--security-opt","no-new-privileges","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{old}:/data",NEW)
            require(docker("exec",NAME,"id","-u")=="0","legacy UID not preserved")
            d=client();d.cookie=d.login()
            require(d.api("GET","/api/images/count")["total"]==len(images),"same-mount migration count mismatch")
            for path,digest in images.items():
                require(sha(d.raw("GET",path,cookie="")[0])==digest,"same-mount legacy URL broke")
            docker("restart",NAME);d=client();d.cookie=d.login()
            require(d.api("GET","/api/images/count")["total"]==len(images),"same-mount restart lost data")
            require(subprocess.check_output(["sudo","sha256sum",str(old/"pichost.db")],text=True).split()[0]==before,"same-mount migration modified source")
            require(d.api("GET","/api/startup")["stage"]=="ready","startup status did not reach ready")
            require(subprocess.check_output(["sudo","stat","-c","%u:%g:%a",str(old),str(old/"pichost.db")],text=True)==original_stat,"source ownership or permissions changed")
            report["checks"]["same_data_mount_migration_and_restart"]=True
            report["checks"]["legacy_permissions_preserved"]=True
            docker("stop",NAME);remove_container(out)
            # Only mutate the disposable converted child to model files from beta.8.
            # The original old DB and images must remain untouched.
            subprocess.run(["sudo","chown","-R","10001:10001",str(old/"current")],check=True)
            docker("run","-d","--cap-drop","ALL","--cap-add","DAC_OVERRIDE","--cap-add","FOWNER","--security-opt","no-new-privileges","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{old}:/data",NEW)
            d=client();d.cookie=d.login()
            require(d.api("GET","/api/images/count")["total"]==len(images),"prior preview UID compatibility failed")
            report["checks"]["prior_preview_uid_compatibility"]=True
            docker("stop",NAME);remove_container(out)
            broken=root/"broken";broken.mkdir(mode=0o755)
            (broken/"pichost.db").write_bytes(b"not sqlite")
            docker("run","-d","--cap-drop","ALL","--cap-add","DAC_OVERRIDE","--cap-add","FOWNER","--security-opt","no-new-privileges","--name",NAME,"-p",f"127.0.0.1:{PORT}:6892","-v",f"{broken}:/data",NEW)
            probe=Server("/unused",Path("."),Path("."));probe.port=PORT
            for _ in range(120):
                try:
                    if probe.api("GET","/api/startup")["stage"]=="failed":break
                except (OSError,RuntimeError):pass
                time.sleep(.5)
            else:raise RuntimeError("failed migration status unavailable")
            html,_=probe.raw("GET","/",expected=(503,))
            require(b"PicHost" in html,"startup page missing")
            probe.api("POST","/api/setup",{"username":"replacement","password":PASSWORD},expected=(503,))
            probe.api("GET","/api/health",expected=(503,))
            require((broken/"pichost.db").read_bytes()==b"not sqlite","failed source overwritten")
            require(not (broken/"pichost-v2.db").exists(),"new empty database created")
            report["checks"]["failed_upgrade_blocks_setup"]=True
            report["images_verified"]=len(images)
        report["status"]="passed"
    finally:
        remove_container(out)
        for volume in (VOLUME,IMPORT):
            subprocess.run(["docker","volume","rm",volume],check=False,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        save_report(out/"report.json",report)


if __name__=="__main__":
    run()
