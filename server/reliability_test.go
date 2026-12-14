package main

import (
 "bytes"
 "context"
 "image/color"
 "os"
 "path/filepath"
 "testing"
)

func TestInterruptedLocalCreate(t *testing.T){
 dir:=t.TempDir();a,e:=newApp(dir);if e!=nil{t.Fatal(e)}
 raw:=fixturePNG(t,color.White);key:="images/2026/01/00000000000000000000000000000001.png"
 if e=os.MkdirAll(filepath.Dir(a.imagePath(key)),0700);e!=nil{t.Fatal(e)}
 if e=a.beginLocalJournal(key,"create","create-"+randomToken(16),hashBytes(raw));e!=nil{t.Fatal(e)}
 if e=os.WriteFile(a.imagePath(key),raw,0600);e!=nil{t.Fatal(e)}
 if e=a.db.Close();e!=nil{t.Fatal(e)}
 a,e=newApp(dir);if e!=nil{t.Fatal(e)};defer a.db.Close()
 if _,e=os.Stat(a.imagePath(key));!os.IsNotExist(e){t.Fatal("uncommitted local upload survived recovery")}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM local_file_journal").Scan(&n);e!=nil||n!=0{t.Fatal("journal not cleared")}
}
func TestUploadAuthorizationBeforeCommit(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin')");e!=nil{t.Fatal(e)}
 f,e:=a.stage(bytes.NewReader(fixturePNG(t,color.White)),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 if _,_,e=a.storeImageChecked(context.Background(),f,&user{ID:1,Role:"admin"},"web",nil,"",func()bool{return false});e==nil{t.Fatal("revoked credential accepted")}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM images").Scan(&n);e!=nil||n!=0{t.Fatal("unauthorized write")}
}
