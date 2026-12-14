package main
import (
 "archive/tar"
 "bytes"
 "compress/gzip"
 "context"
 "encoding/json"
 "image"
 "image/png"
 "io"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestBackupRoundTrip(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();defer a.stopJobs()
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin')");e!=nil{t.Fatal(e)}
 var raw bytes.Buffer;if e=png.Encode(&raw,image.NewRGBA(image.Rect(0,0,8,8)));e!=nil{t.Fatal(e)}
 f,e:=a.stage(&raw,"test.png");if e!=nil{t.Fatal(e)}
 u:=&user{ID:1,Username:"admin",Role:"admin"}
 i,_,e:=a.storeImage(context.Background(),f,u,"web",nil);if e!=nil{t.Fatal(e)}
 j,e:=a.startJob("full_export",M{},a.exportArchive);if e!=nil{t.Fatal(e)}
 a.jobWG.Wait();done,e:=a.job(j.ID);if e!=nil||done.Status!="done"{t.Fatalf("export failed: %+v %v",done,e)}
 path:=filepath.Join(a.dir,"backups",done.Archive)
 h,e:=a.readArchive(context.Background(),path,func(v archiveImage,r io.Reader)error{_,e:=io.Copy(io.Discard,r);return e});if e!=nil||h.ImageCount!=1{t.Fatalf("invalid archive: %v",e)}
 if n,_:=a.deleteOne(u,i.Key);n!=200{t.Fatal("delete failed")}
 j,e=a.startJob("full_restore",M{},func(ctx context.Context,id string)error{return a.restoreArchive(ctx,id,path,"skip")});if e!=nil{t.Fatal(e)}
 a.jobWG.Wait();done,e=a.job(j.ID);if e!=nil||done.Status!="done"{t.Fatalf("restore failed: %+v %v",done,e)}
 if _,e=os.Stat(a.imagePath(i.Key));e!=nil{t.Fatal(e)}
 if e=a.restoreArchive(context.Background(),j.ID,path,"skip");e!=nil{t.Fatal(e)}
 if e=a.restoreArchive(context.Background(),j.ID,path,"overwrite");e==nil{t.Fatal("overwrote existing image")}
 var count int;if e=a.db.QueryRow("SELECT COUNT(*) FROM images").Scan(&count);e!=nil||count!=1{t.Fatal("invalid image count")}
}
func TestArchiveRejectsTraversal(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 p:=filepath.Join(a.dir,"bad.tar.gz");f,e:=os.Create(p);if e!=nil{t.Fatal(e)}
 gz:=gzip.NewWriter(f);tw:=tar.NewWriter(gz)
 _=writeJSONEntry(tw,"manifest.json",archiveHeader{FormatVersion:2,ImageCount:1,ImageBytes:1})
 meta:=archiveImage{Key:"../outside",Username:"admin",Size:1}
 raw,_:=json.Marshal(meta);_ = tw.WriteHeader(&tar.Header{Name:"metadata.json",Mode:0600,Size:int64(len(raw))});_,_=tw.Write(raw)
 _=tw.Close();_=gz.Close();_=f.Close()
 if _,e=a.readArchive(context.Background(),p,func(v archiveImage,r io.Reader)error{return nil});e==nil{t.Fatal("accepted unsafe archive")}
}
func TestJobCancellation(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();defer a.stopJobs()
 entered:=make(chan struct{});release:=make(chan struct{})
 j,e:=a.startJob("backend_sync",M{},func(ctx context.Context,id string)error{close(entered);<-ctx.Done();<-release;return ctx.Err()});if e!=nil{t.Fatal(e)}
 select{case <-entered:case <-time.After(time.Second):t.Fatal("job did not start")}
 a.jobMu.Lock();a.jobCancel();a.jobMu.Unlock()
 if _,e=a.startJob("full_export",M{},a.exportArchive);e!=errJobBusy{t.Fatal("job lock released prematurely")}
 close(release);a.jobWG.Wait()
 done,e:=a.job(j.ID);if e!=nil||done.Status!="failed"||done.Error!="Cancelled"{t.Fatalf("unexpected job state: %+v",done)}
}
