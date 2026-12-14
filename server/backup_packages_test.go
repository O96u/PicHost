package main

import (
 "bytes"
 "net/http"
 "os"
 "path/filepath"
 "testing"
)

func TestBackupPackageManagement(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 h:=a.handler();w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);cookie:=w.Result().Cookies()[0]
 name:=randomToken(16)+".phost.tar.gz.age";path:=filepath.Join(a.dir,"backups",name);raw:=[]byte("test encrypted archive fixture")
 if e=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
 api:="/api/admin/backup/packages/"+name
 requireCode(t,invoke(h,"GET",api,"",nil),401)
 requireCode(t,invoke(h,"DELETE",api,"",nil),401)
 w=invoke(h,"GET",api,"",cookie);requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("backup download mismatch")}
 if _,e=a.db.Exec("INSERT INTO backup_jobs(id,type,status,archive,created_at) VALUES(?,'full_export','done',?,?)",randomToken(16),name,now());e!=nil{t.Fatal(e)}
 a.storageMu.Lock();requireCode(t,invoke(h,"DELETE",api,"",cookie),409);a.storageMu.Unlock()
 requireCode(t,invoke(h,"DELETE",api,"",cookie),200)
 requireCode(t,invoke(h,"GET",api,"",cookie),404)
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM backup_jobs WHERE archive=?",name).Scan(&n);e!=nil||n!=0{t.Fatal("stale archive reference")}
 if _,e=os.Stat(path);!os.IsNotExist(e){t.Fatal("backup was not removed")}
 requireCode(t,invoke(h,http.MethodDelete,"/api/admin/backup/packages/not-an-archive","",cookie),400)
}
