package main

import (
 "archive/tar"
 "bytes"
 "compress/gzip"
 "context"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "image/color"
 "net/http"
 "os"
 "path/filepath"
 "testing"
 "golang.org/x/crypto/scrypt"
)

const legacyTestSchema = "CREATE TABLE users(id INTEGER PRIMARY KEY,username TEXT,password_hash TEXT,role TEXT,created_at TEXT,api_token TEXT,auto_delete_days INTEGER DEFAULT 0,auto_delete_enabled_at TEXT);" +
 "CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT,updated_at TEXT);" +
 "CREATE TABLE storage_backends(id TEXT PRIMARY KEY,name TEXT,type TEXT,config_json TEXT,secret_json TEXT,serving_mode TEXT,public_url TEXT,quota_bytes INTEGER,enabled INTEGER,is_default INTEGER,sort_order INTEGER);" +
 "CREATE TABLE images(key TEXT PRIMARY KEY,backend_id TEXT,user_id INTEGER,folder TEXT,original_name TEXT,content_type TEXT,size INTEGER,uploaded_at TEXT);" +
 "CREATE TABLE activity_logs(id INTEGER PRIMARY KEY,key TEXT,action TEXT,source TEXT);" +
 "CREATE TABLE storage_object_refs(backend_id TEXT,key TEXT,ref_json TEXT);" +
 "CREATE TABLE tags(id INTEGER PRIMARY KEY,user_id INTEGER,name TEXT,color TEXT,created_at TEXT);" +
 "CREATE TABLE image_tags(image_key TEXT,tag_id INTEGER);"

const oldToken="old-personal-token-123456789"
const oldPassword="legacy-password-123"

func legacyFixture(t *testing.T,dir string,remote bool)map[string][]byte{
 t.Helper()
 db,e:=sql.Open("sqlite",filepath.Join(dir,"pichost.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 if _,e=db.Exec(legacyTestSchema);e!=nil{t.Fatal(e)}
 salt:="0123456789abcdef0123456789abcdef"
 hash,e:=scrypt.Key([]byte(oldPassword),[]byte(salt),16384,8,1,64);if e!=nil{t.Fatal(e)}
 stored:="scrypt$16384$8$1$"+salt+"$"+hex.EncodeToString(hash)
 for i,name:=range []string{"admin","member"}{
  role:="user";token:="";if i==0{role="admin";token=oldToken}
  if _,e=db.Exec("INSERT INTO users(id,username,password_hash,role,created_at,api_token) VALUES(?,?,?,?,?,?)",i+1,name,stored,role,now(),token);e!=nil{t.Fatal(e)}
 }
 for k,v:=range map[string]string{"hide_folder_in_url":"true","webp_quality":"77","allow_registration":"false"}{
  if _,e=db.Exec("INSERT INTO settings VALUES(?,?,?)",k,v,now());e!=nil{t.Fatal(e)}
 }
 if _,e=db.Exec("INSERT INTO storage_backends VALUES('local','Local','local','{}','{}','proxy','',NULL,1,1,0)");e!=nil{t.Fatal(e)}
 raw:=fixturePNG(t,color.White)
 items:=map[string][]byte{"images/ABC123.png":raw,"images/2024/01/MixedCase.png":raw,"images/blog/third.png":raw}
 for key,data:=range items{
  p:=filepath.Join(dir,key);if e=os.MkdirAll(filepath.Dir(p),0700);e!=nil{t.Fatal(e)};if e=os.WriteFile(p,data,0600);e!=nil{t.Fatal(e)}
  if _,e=db.Exec("INSERT INTO images VALUES(?,'local',2,'images','old.png','image/png',?,?)",key,len(data),now());e!=nil{t.Fatal(e)}
 }
 if _,e=db.Exec("INSERT INTO tags VALUES(1,2,'legacy',NULL,?)",now());e!=nil{t.Fatal(e)}
 if _,e=db.Exec("INSERT INTO image_tags VALUES('images/ABC123.png',1)");e!=nil{t.Fatal(e)}
 if remote{
  if _,e=db.Exec("INSERT INTO storage_backends VALUES('tg-old','Telegram','telegram',?,?,'proxy','',NULL,1,0,1)","{\"chatId\":\"-100123\"}","{\"botToken\":\"fixture-token\"}");e!=nil{t.Fatal(e)}
  if _,e=db.Exec("INSERT INTO images VALUES('images/remote.png','tg-old',1,'images','remote.png','image/png',?,?)",len(raw),now());e!=nil{t.Fatal(e)}
  if _,e=db.Exec("INSERT INTO storage_object_refs VALUES('tg-old','images/remote.png',?)","{\"fileId\":\"old-file\",\"messageId\":123}");e!=nil{t.Fatal(e)}
 }
 return items
}

func TestLegacyMigrationAndRestart(t *testing.T){
 dir:=t.TempDir();items:=legacyFixture(t,dir,true)
 before,e:=os.ReadFile(filepath.Join(dir,"pichost.db"));if e!=nil{t.Fatal(e)}
 target,e:=startupDataDir(dir);if e!=nil{t.Fatal(e)}
 if target!=filepath.Join(dir,"current"){t.Fatal(target)}
 after,e:=os.ReadFile(filepath.Join(dir,"pichost.db"));if e!=nil||!bytes.Equal(before,after){t.Fatal("source database changed")}
 a,e:=newApp(target);if e!=nil{t.Fatal(e)};defer a.db.Close()
 var hash string;if e=a.db.QueryRow("SELECT password_hash FROM users WHERE id=1").Scan(&hash);e!=nil||!verifyPassword(oldPassword,hash)||verifyPassword("wrong-password",hash){t.Fatal("legacy password not compatible")}
 if u:=a.token(oldToken,true);u==nil||u.ID!=1{t.Fatal("legacy personal upload token missing")}
 if u:=a.token(oldToken,false);u!=nil{t.Fatal("legacy token unexpectedly got management permission")}
 for key,raw:=range items{
  for _,path:=range []string{"/"+key,"/"+key[len("images/"):],"/"+filepath.Base(key)}{
   w:=invoke(a.handler(),http.MethodGet,path,"",nil);if w.Code!=200||!bytes.Equal(w.Body.Bytes(),raw){t.Fatalf("old URL failed: %s: %d",path,w.Code)}
  }
 }
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM image_tags").Scan(&n);e!=nil||n!=1{t.Fatal("tag relation missing")}
 var ref string;if e=a.db.QueryRow("SELECT ref FROM remote_objects WHERE image_key='images/remote.png'").Scan(&ref);e!=nil{t.Fatal(e)}
 var tg telegramRef;if json.Unmarshal([]byte(ref),&tg)!=nil||tg.FileID!="old-file"||tg.MessageID!=123{t.Fatal("telegram reference mismatch")}
 b,e:=a.backend("tg-old");if e!=nil||b.Secret.BotToken!="fixture-token"{t.Fatal("encrypted credential migration")}
 if next,e:=startupDataDir(dir);e!=nil||next!=target{t.Fatalf("repeat migration: %s %v",next,e)}
 if e=migrateLegacy(context.Background(),dir,target,false);e==nil{t.Fatal("existing target overwritten")}
 for _,key:=range []string{"images/../secret.png","images//x.png","images/x/../../x.png","images/x%2fsecret.png","images/.hidden.png","images/foo.exe"}{if imageKey.MatchString(key){t.Fatal("unsafe image key: "+key)}}
}

func TestLegacyFailureLeavesSourceAndNoTarget(t *testing.T){
 dir:=t.TempDir();items:=legacyFixture(t,dir,false)
 for k:=range items{if e:=os.Remove(filepath.Join(dir,k));e!=nil{t.Fatal(e)};break}
 target:=filepath.Join(dir,"current")
 if _,e:=startupDataDir(dir);e==nil{t.Fatal("missing image migration accepted")}
 if _,e:=os.Stat(target);!os.IsNotExist(e){t.Fatal("partial target exposed")}
 if _,e:=os.Stat(filepath.Join(dir,"pichost.db"));e!=nil{t.Fatal("source deleted")}
}

func legacyTar(t *testing.T,source,archive string,items map[string][]byte,evil bool){
 t.Helper();f,e:=os.Create(archive);if e!=nil{t.Fatal(e)}
 gz:=gzip.NewWriter(f);tw:=tar.NewWriter(gz)
 write:=func(name string,raw []byte){t.Helper();if e:=tw.WriteHeader(&tar.Header{Name:name,Mode:0600,Size:int64(len(raw))});e!=nil{t.Fatal(e)};if _,e:=tw.Write(raw);e!=nil{t.Fatal(e)}}
 db,e:=os.ReadFile(filepath.Join(source,"pichost.db"));if e!=nil{t.Fatal(e)}
 var size int;for _,raw:=range items{size+=len(raw)}
 m,_:=json.Marshal(M{"formatVersion":1,"appVersion":"1.4.5","imageCount":len(items),"imageBytes":size,"includesDatabase":true})
 write("./manifest.json",m);write("./database/pichost.sqlite",db)
 for k,raw:=range items{write("./blobs/"+k,raw)}
 if evil{write("../../escaped.png",[]byte("bad"))}
 if e=tw.Close();e!=nil{t.Fatal(e)};if e=gz.Close();e!=nil{t.Fatal(e)};if e=f.Close();e!=nil{t.Fatal(e)}
}

func TestLegacyArchiveImport(t *testing.T){
 root:=t.TempDir();source:=filepath.Join(root,"old");if e:=os.Mkdir(source,0700);e!=nil{t.Fatal(e)}
 items:=legacyFixture(t,source,false)
 archive:=filepath.Join(root,"site.phost.tar.gz");legacyTar(t,source,archive,items,false)
 target:=filepath.Join(root,"imported")
 if e:=importLegacyArchive(context.Background(),archive,target);e!=nil{t.Fatal(e)}
 a,e:=newApp(target);if e!=nil{t.Fatal(e)};defer a.db.Close()
 if a.token(oldToken,true)!=nil{t.Fatal("old archive token imported")}
 for k,raw:=range items{b,e:=os.ReadFile(filepath.Join(target,k));if e!=nil||!bytes.Equal(b,raw){t.Fatal("archive image differs")}}
 evil:=filepath.Join(root,"evil.tar.gz");legacyTar(t,source,evil,items,true)
 failed:=filepath.Join(root,"failed")
 if e=importLegacyArchive(context.Background(),evil,failed);e==nil{t.Fatal("unsafe archive accepted")}
 if _,e=os.Stat(failed);!os.IsNotExist(e){t.Fatal("partial archive exposed")}
}

func TestExistingPreviewRemappedToData(t *testing.T){
 dir:=t.TempDir()
 a,e:=newApp(dir);if e!=nil{t.Fatal(e)};a.db.Close()
 if got,e:=startupDataDir(dir);e!=nil||got!=dir{t.Fatalf("existing preview not reused: %s %v",got,e)}
}

func TestStartupDetectionAndMigrationStages(t *testing.T){
 t.Setenv("LEGACY_DATA_DIR","")
 fresh:=t.TempDir()
 if got,e:=startupDataDir(fresh);e!=nil||got!=fresh{t.Fatalf("fresh directory: %s %v",got,e)}
 if e:=os.Mkdir(filepath.Join(fresh,"images"),0700);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(filepath.Join(fresh,"images","orphan.png"),[]byte("old"),0600);e!=nil{t.Fatal(e)}
 if _,e:=startupDataDir(fresh);e==nil{t.Fatal("orphaned data accepted as fresh")}
 empty:=t.TempDir()
 if e:=os.WriteFile(filepath.Join(empty,"pichost-v2.db"),nil,0600);e!=nil{t.Fatal(e)}
 if _,e:=startupDataDir(empty);e==nil{t.Fatal("empty existing database accepted")}
 dir:=t.TempDir();legacyFixture(t,dir,false)
 var stages []string
 target,e:=startupDataDirContext(context.Background(),dir,func(stage string){stages=append(stages,stage)})
 if e!=nil||target!=filepath.Join(dir,"current"){t.Fatalf("upgrade: %s %v",target,e)}
 expected:=[]string{"detecting","snapshot","accounts","images","verifying","publishing"}
 if len(stages)!=len(expected){t.Fatalf("stages: %v",stages)}
 for i,stage:=range stages{if stage!=expected[i]{t.Fatalf("stages: %v",stages)}}
 stages=nil
 if got,e:=startupDataDirContext(context.Background(),dir,func(stage string){stages=append(stages,stage)});e!=nil||got!=target||len(stages)!=1{t.Fatalf("repeat startup: %s %v %v",got,e,stages)}
}
