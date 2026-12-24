package main
import (
 "bytes"
 "context"
 "encoding/base64"
 "image/color"
 "os"
 "path/filepath"
 "testing"
)
func TestEncryptedSiteRestore(t *testing.T){
 ctx:=context.Background();a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();defer a.stopJobs()
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin')");e!=nil{t.Fatal(e)}
 if e=a.applyConfig(M{"loginVerificationMethod":"cap","capApiEndpoint":"https://cap.example","capSecret":"private-value","siteName":"Restored PicHost","siteLogo":base64.StdEncoding.EncodeToString(fixturePNG(t,color.White)),"siteTimeZone":"Asia/Shanghai"});e!=nil{t.Fatal(e)}
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 u:=&user{ID:1,Username:"admin",Role:"admin"};i,_,e:=a.storeImage(ctx,f,u,"web",nil);if e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO tags(user_id,name,color,created_at) VALUES(1,'test','#ffffff',?)",now());e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO image_tags(image_key,tag_id) VALUES(?,1)",i.Key);e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO random_routes(name,path,enabled,all_images,user_id,tag_mode,created_at,updated_at) VALUES('test','cover',1,0,1,'or',?,?)",now(),now());e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO random_route_tags(route_id,tag_id,mode) VALUES(1,1,'allow')");e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec(settingSQL,"randomEnabled","true");e!=nil{t.Fatal(e)}
 if n,_:=a.removeImage(u,i.Key);n!=200{t.Fatal("trash failed")}
 if _,e=a.db.Exec("INSERT INTO tokens(user_id,token_hash,prefix,scope,created_at) VALUES(1,'hash','prefix','upload',?)",now());e!=nil{t.Fatal(e)}
 password:="test-backup-password";j,e:=a.startJob("full_export",M{"scope":"encrypted-site"},func(ctx context.Context,id string)error{return a.exportSite(ctx,id,password)});if e!=nil{t.Fatal(e)}
 a.jobWG.Wait();done,e:=a.job(j.ID);if e!=nil||done.Status!="done"{t.Fatalf("site export failed: %+v %v",done,e)}
 path:=filepath.Join(a.dir,"backups",done.Archive);target:=filepath.Join(t.TempDir(),"restored")
 if e=restoreSite(ctx,path,target,"incorrect-password");e==nil{t.Fatal("wrong password accepted")}
 if _,e=os.Stat(target);!os.IsNotExist(e){t.Fatal("failed restore exposed target")}
 if e=restoreSite(ctx,path,target,password);e!=nil{t.Fatal(e)}
 if e=restoreSite(ctx,path,target,password);e==nil{t.Fatal("existing directory overwritten")}
 b,e:=newApp(target);if e!=nil{t.Fatal(e)};defer b.db.Close()
 if b.setting("randomEnabled","false")!="true"{t.Fatal("random service state restore failed")}
 if b.secretSetting("capSecret")!="private-value"{t.Fatal("secret restore failed")}
 if b.setting("siteName","")!="Restored PicHost"||b.siteLocation().String()!="Asia/Shanghai"{t.Fatal("site defaults restore failed")}
 if _,e:=decodeBrandAsset(b.setting("siteLogo",""));e!=nil{t.Fatal("site logo restore failed",e)}
 got,e:=os.ReadFile(b.imagePath(i.Key));if e!=nil||!bytes.Equal(got,raw){t.Fatal("image restore failed")}
 for table,want:=range map[string]int{"users":1,"images":1,"image_trash":1,"image_tags":1,"random_routes":1,"random_route_tags":1,"tokens":0,"sessions":0}{var n int;if e=b.db.QueryRow("SELECT COUNT(*) FROM "+table).Scan(&n);e!=nil||n!=want{t.Fatalf("%s count %d, expected %d: %v",table,n,want,e)}}
}
func TestLocalJournalRestart(t *testing.T){
 dir:=t.TempDir();a,e:=newApp(dir);if e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin')");e!=nil{t.Fatal(e)}
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)}
 i,_,e:=a.storeImage(context.Background(),f,&user{ID:1,Username:"admin",Role:"admin"},"web",nil);if e!=nil{t.Fatal(e)}
 name:="delete-"+randomToken(16);if e=a.beginLocalJournal(i.Key,"delete",name,"");e!=nil{t.Fatal(e)}
 if e=os.Rename(a.imagePath(i.Key),filepath.Join(dir,"staging",name));e!=nil{t.Fatal(e)}
 a.db.Close();a,e=newApp(dir);if e!=nil{t.Fatal(e)};defer a.db.Close()
 got,e:=os.ReadFile(a.imagePath(i.Key));if e!=nil||!bytes.Equal(got,raw){t.Fatal("journal did not recover file")}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM local_file_journal").Scan(&n);e!=nil||n!=0{t.Fatal("journal not cleared")}
}
