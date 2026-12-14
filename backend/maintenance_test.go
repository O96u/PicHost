package main
import (
 "bytes"
 "context"
 "image"
 "image/png"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestRetentionOnlyAfterEnabled(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin')");e!=nil{t.Fatal(e)}
 if e=a.applyConfig(M{"deduplicateImages":false});e!=nil{t.Fatal(e)}
 u:=&user{ID:1,Username:"admin",Role:"admin"}
 add:=func()string{var raw bytes.Buffer;if e:=png.Encode(&raw,image.NewRGBA(image.Rect(0,0,8,8)));e!=nil{t.Fatal(e)};f,e:=a.stage(&raw,"test.png");if e!=nil{t.Fatal(e)};i,_,e:=a.storeImage(context.Background(),f,u,"web",nil);if e!=nil{t.Fatal(e)};return i.Key}
 old,newer:=add(),add()
 if _,e=a.db.Exec(retentionSQL,1,1,time.Now().Add(-72*time.Hour).UTC().Format(time.RFC3339));e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("UPDATE images SET uploaded_at=? WHERE key=?",time.Now().Add(-96*time.Hour).UTC().Format(time.RFC3339),old);e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("UPDATE images SET uploaded_at=? WHERE key=?",time.Now().Add(-48*time.Hour).UTC().Format(time.RFC3339),newer);e!=nil{t.Fatal(e)}
 if n:=a.cleanupExpired(context.Background());n!=1{t.Fatalf("deleted %d",n)}
 if _,e=os.Stat(a.imagePath(old));e!=nil{t.Fatal("deleted pre-policy image")}
 if _,e=os.Stat(a.imagePath(newer));e!=nil{t.Fatal("trash file removed early")}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM image_trash WHERE image_key=?",newer).Scan(&n);e!=nil||n!=1{t.Fatal("expired image not trashed")}
 if _,e=a.db.Exec("UPDATE image_trash SET purge_at=? WHERE image_key=?",time.Now().Add(-time.Hour).UTC().Format(time.RFC3339),newer);e!=nil{t.Fatal(e)}
 a.purgeExpiredTrash(context.Background());if _,e=os.Stat(a.imagePath(newer));!os.IsNotExist(e){t.Fatal("purge did not remove expired file")}
}
func TestThumbnailCache(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 path:=filepath.Join(a.dir,"thumbnails","test.jpg");a.saveThumb(path,[]byte("jpeg"))
 if _,e=os.Stat(path);e!=nil{t.Fatal(e)}
 at:=time.Now().Add(-8*24*time.Hour);if e=os.Chtimes(path,at,at);e!=nil{t.Fatal(e)}
 a.thumbMu.Lock();a.pruneThumbsLocked();a.thumbMu.Unlock()
 if _,e=os.Stat(path);!os.IsNotExist(e){t.Fatal("expired cache retained")}
}
