"""Verify image archive and encrypted site recovery using actual HTTP and CLI."""
import argparse
import contextlib
import sqlite3
import subprocess
import tempfile
import time
from pathlib import Path
from common import Server, BACKUP_PASSWORD, PASSWORD, require, sha, verify_files, save_report

RESTORE="/api/admin/backup/restore"


def snapshot(data):
    with contextlib.closing(sqlite3.connect(str(data/"pichost-v2.db"))) as db:
        queries={
            "users":"SELECT username,role,password_hash FROM users ORDER BY username",
            "images":"SELECT i.key,u.username,i.original_name,i.size,i.content_type FROM images i JOIN users u ON u.id=i.user_id ORDER BY i.key",
            "tags":"SELECT u.username,t.name,t.color,it.image_key FROM image_tags it JOIN tags t ON t.id=it.tag_id JOIN users u ON u.id=t.user_id ORDER BY 1,2,4",
            "trash":"SELECT image_key FROM image_trash ORDER BY 1",
            "quota":"SELECT u.username,p.quota_bytes,p.disabled FROM user_policies p JOIN users u ON u.id=p.user_id ORDER BY 1",
            "settings":"SELECT key,value FROM settings WHERE key IN ('webpQuality','compressionMode','allow_registration') ORDER BY key",
        }
        return {k:db.execute(q).fetchall() for k,q in queries.items()}


def restore(binary,archive,target,password,ok,log):
    start=time.monotonic()
    p=subprocess.run([str(Path(binary).resolve()),"restore-site",str(archive),str(target)],
                     input=password+"\n",text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=600)
    with log.open("a") as f: f.write(p.stdout)
    require((p.returncode==0)==ok,"unexpected restore command result")
    if not ok: require(not target.exists(),"failed restore exposed target")
    return round(time.monotonic()-start,2)


def run(binary,count,out):
    require(20<=count<=10000,"fixture count outside allowed range")
    out.mkdir(parents=True,exist_ok=True)
    report={"status":"failed","fixture_images":count,"checks":{}}
    checks=report["checks"]
    try:
        with tempfile.TemporaryDirectory(prefix="pichost-backup-") as tmp:
            root=Path(tmp);source=root/"source";target=root/"restored";plain=root/"image-only"
            a=Server(binary,source,out/"source.log")
            a.start()
            try:
                a.setup();a.create_user()
                member=a.login("member")
                a.api("POST","/api/tags",{"name":"archive-admin"})
                a.api("POST","/api/tags",{"name":"archive-member"},cookie=member)
                images,_=a.seed(count-10,tags=("archive-admin",))
                extra,_=a.seed(10,start=count,cookie=member,tags=("archive-member",))
                images.update(extra)
                trash=next(iter(images))
                require(a.api("DELETE","/api/images",{"key":trash})["success"],"trash fixture failed")
                active={k:v for k,v in images.items() if k!=trash}
                token=a.api("POST","/api/user/api-token/regenerate",{"scope":"manage"})["apiUploadToken"]
                a.api("GET","/api/images",cookie="",headers={"Auth-Token":token})
                j=a.job("/api/admin/backup/export")
                raw=a.download(j)
                report["image_archive_bytes"]=len(raw)
                j=a.job("/api/admin/backup/site-export",{"password":BACKUP_PASSWORD})
                encrypted=a.download(j)
                report["encrypted_archive_bytes"]=len(encrypted)
                archive=root/"site.age";archive.write_bytes(encrypted)
                original_cookie=a.cookie
            finally:
                a.stop()
            verify_files(source,images)
            original=snapshot(source)
            require(len(original["users"])==2 and len(original["tags"])==count and len(original["trash"])==1,"source fixture metadata incomplete")
            require(len(original["settings"])==3,"source fixture settings missing")
            checks["source_integrity"]=True

            b=Server(binary,plain,out/"image-restore.log")
            b.start()
            try:
                b.setup();b.create_user()
                b.job(RESTORE,archive=raw)
                require(b.api("GET","/api/images/count")["total"]==count-1,"image archive count mismatch")
                b.job(RESTORE,archive=raw)
                require(b.api("GET","/api/images/count")["total"]==count-1,"skip conflicts duplicated images")
                b.job(RESTORE,archive=raw[:len(raw)//2],expected="failed")
                require(b.api("GET","/api/images/count")["total"]==count-1,"corrupt archive changed index")
            finally:
                b.stop()
            verify_files(plain,active)
            require(snapshot(plain)["images"]==[r for r in original["images"] if r[0]!=trash],"image archive ownership or metadata mismatch")
            checks["image_archive_restore_and_skip"]=True
            checks["image_archive_truncation_rejected"]=True

            log=out/"offline-restore.log"
            restore(binary,archive,root/"bad-password","wrong-archive-password",False,log)
            checks["wrong_password_rejected"]=True
            damaged=bytearray(encrypted);damaged[len(damaged)//2]^=1
            corrupted=root/"corrupt.age";corrupted.write_bytes(damaged)
            restore(binary,corrupted,root/"bad-corruption",BACKUP_PASSWORD,False,log)
            checks["corruption_rejected"]=True
            truncated=root/"truncated.age";truncated.write_bytes(encrypted[:len(encrypted)//2])
            restore(binary,truncated,root/"bad-truncated",BACKUP_PASSWORD,False,log)
            checks["truncation_rejected"]=True
            report["restore_seconds"]=restore(binary,archive,target,BACKUP_PASSWORD,True,log)
            existing=target/"sentinel";existing.write_text("keep")
            p=subprocess.run([str(Path(binary).resolve()),"restore-site",str(archive),str(target)],
                             input=BACKUP_PASSWORD+"\n",text=True,capture_output=True,timeout=120)
            require(p.returncode!=0 and existing.read_text()=="keep","existing target overwritten")
            checks["existing_target_protected"]=True
            verify_files(target,images)
            require(snapshot(target)==original,"restored metadata differs")
            with contextlib.closing(sqlite3.connect(str(target/"pichost-v2.db"))) as db:
                for table in ("tokens","sessions"):
                    require(db.execute("SELECT COUNT(*) FROM "+table).fetchone()[0]==0,"credentials survived restore")
                require(db.execute("SELECT value FROM settings WHERE key='backupIntervalHours'").fetchone()==("0",),"backup scheduler not disabled")
                require(db.execute("SELECT DISTINCT backend_id FROM images").fetchall()==[("local",)],"images not restored locally")
            checks["encrypted_site_integrity_and_metadata"]=True
            c=Server(binary,target,out/"restored.log")
            c.start()
            try:
                c.api("GET","/api/images",cookie="",headers={"Auth-Token":token},expected=(401,))
                c.api("GET","/api/auth/me",cookie=original_cookie,expected=(401,))
                c.cookie=c.login()
                member=c.login("member")
                require(c.api("GET","/api/images/count",cookie=member)["total"]==10,"member access mismatch")
                require(c.api("GET","/api/images/count")["total"]==count-1,"admin gallery mismatch")
                require(c.api("GET","/api/images/trash")["total"]==1,"trash not restored")
                c.raw("GET","/"+trash,expected=(404,))
                for key,digest in active.items():
                    require(sha(c.raw("GET","/"+key)[0])==digest,"restored HTTP original mismatch")
                require(c.api("POST","/api/images/trash/restore",{"key":trash})["success"],"restored trash operation failed")
                require(sha(c.raw("GET","/"+trash)[0])==images[trash],"restored trash bytes mismatch")
                newtoken=c.api("POST","/api/user/api-token/regenerate",{"scope":"manage"})["apiUploadToken"]
                c.api("GET","/api/images",cookie="",headers={"Auth-Token":newtoken})
            finally:
                c.stop()
            checks["login_permissions_and_token_rotation"]=True
            checks["all_original_http_hashes"]=True
            report["verified_originals"]=count
            report["status"]="passed"
    finally:
        save_report(out/"report.json",report)


if __name__=="__main__":
    p=argparse.ArgumentParser()
    p.add_argument("--binary",required=True)
    p.add_argument("--images",type=int,default=1000)
    p.add_argument("--output",type=Path,required=True)
    args=p.parse_args()
    run(args.binary,args.images,args.output)
