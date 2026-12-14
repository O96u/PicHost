package main

import (
 "archive/tar"
 "compress/gzip"
 "context"
 "crypto/sha256"
 "database/sql"
 "syscall"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "time"
)
const archiveLimit int64=20<<30
const archiveEntries=100000
type archiveHeader struct{ FormatVersion int; AppVersion,CreatedAt string; ImageCount int; ImageBytes int64 }
type archiveImage struct{ Key,Username,Name,Mime,At,Source,Hash string; Size int64 }
type archiveObject struct{ archiveImage; BackendID,Ref,ExpectedHash string; UserID int64 }
type restoredObject struct{ archiveImage; path string; width,height int; overwrite bool }
type cancelReader struct{ctx context.Context; r io.Reader}
func(c cancelReader)Read(p []byte)(int,error){if e:=c.ctx.Err();e!=nil{return 0,e};return c.r.Read(p)}
func (a *app) objects(ctx context.Context,backendID string)([]archiveObject,error){return a.archiveObjects(ctx,backendID,false)}
func (a *app) archiveObjects(ctx context.Context,backendID string,includeTrash bool)([]archiveObject,error){
 q:="SELECT i.key,u.username,i.original_name,i.content_type,i.uploaded_at,i.source,i.size,i.backend_id,COALESCE(o.ref,''),i.user_id,COALESCE(d.sha256,'') FROM images i JOIN users u ON u.id=i.user_id LEFT JOIN remote_objects o ON o.image_key=i.key LEFT JOIN image_details d ON d.image_key=i.key"
 args:=[]any{};if backendID!=""{q+=" WHERE i.backend_id=?";args=append(args,backendID)}else if !includeTrash{q+=" WHERE NOT EXISTS(SELECT 1 FROM image_trash WHERE image_key=i.key)"};q+=" ORDER BY i.key LIMIT 100001"
 rows,e:=a.db.QueryContext(ctx,q,args...);if e!=nil{return nil,e};defer rows.Close()
 out:=[]archiveObject{};for rows.Next(){var v archiveObject;if e=rows.Scan(&v.Key,&v.Username,&v.Name,&v.Mime,&v.At,&v.Source,&v.Size,&v.BackendID,&v.Ref,&v.UserID,&v.ExpectedHash);e!=nil{return nil,e};if !imageKey.MatchString(v.Key)||v.Size<=0||v.Size>maxFile{return nil,errors.New("Invalid indexed object")};out=append(out,v)}
 if len(out)>archiveEntries{return nil,errors.New("Too many images in one job")};return out,rows.Err()
}
func (a *app) objectReader(ctx context.Context,v archiveObject)(io.ReadCloser,error){
 if v.BackendID=="local"{return os.Open(a.imagePath(v.Key))}
 b,e:=a.backend(v.BackendID);if e!=nil{return nil,e};return b.open(ctx,v.Key,v.Ref)
}
func hashCopy(ctx context.Context,w io.Writer,r io.Reader,size int64)(string,error){
 h:=sha256.New();n,e:=io.Copy(io.MultiWriter(w,h),io.LimitReader(cancelReader{ctx,r},size+1));if e!=nil{return "",e};if n!=size{return "",errors.New("Image size mismatch")};return hex.EncodeToString(h.Sum(nil)),nil
}
func (a *app) stageObject(ctx context.Context,v archiveObject)(staged,string,error){
 in,e:=a.objectReader(ctx,v);if e!=nil{return staged{},"",e};defer in.Close()
 f,e:=os.CreateTemp(filepath.Join(a.dir,"staging"),"copy-");if e!=nil{return staged{},"",e}
 hash,e:=hashCopy(ctx,f,in,v.Size);ce:=f.Close();if e==nil{e=ce};if e!=nil{os.Remove(f.Name());return staged{},"",e}
 if v.ExpectedHash!=""&&v.ExpectedHash!=hash{os.Remove(f.Name());return staged{},"",errors.New("Indexed image checksum mismatch")}
 return staged{path:f.Name(),name:v.Name,mime:v.Mime,size:v.Size},hash,nil
}
func writeJSONEntry(tw *tar.Writer,name string,v any)error{
 data,e:=json.Marshal(v);if e!=nil{return e};if len(data)>1<<20{return errors.New("Metadata too large")}
 if e=tw.WriteHeader(&tar.Header{Name:name,Mode:0600,Size:int64(len(data)),Typeflag:tar.TypeReg});e!=nil{return e};_,e=tw.Write(data);return e
}
func (a *app) exportArchive(ctx context.Context,id string)error{
 objects,e:=a.objects(ctx,"");if e!=nil{return e};var size int64;for _,v:=range objects{size+=v.Size;if size>archiveLimit{return errors.New("Archive exceeds configured size limit")}}
 name:=id+".phost.tar.gz";path:=filepath.Join(a.dir,"backups",name);tmp,e:=os.CreateTemp(filepath.Join(a.dir,"backups"),"partial-");if e!=nil{return e};defer os.Remove(tmp.Name());defer tmp.Close()
 gz:=gzip.NewWriter(tmp);tw:=tar.NewWriter(gz)
 if e=writeJSONEntry(tw,"manifest.json",archiveHeader{FormatVersion:2,AppVersion:version,CreatedAt:now(),ImageCount:len(objects),ImageBytes:size});e!=nil{return e}
 for i,v:=range objects{
  if e=ctx.Err();e!=nil{return e}
  e=func()error{
   f,hash,e:=a.stageObject(ctx,v);if e!=nil{return e};defer os.Remove(f.path);v.Hash=hash
   if e=writeJSONEntry(tw,"metadata.json",v.archiveImage);e!=nil{return e}
   if e=tw.WriteHeader(&tar.Header{Name:v.Key,Mode:0600,Size:v.Size,Typeflag:tar.TypeReg});e!=nil{return e}
   in,e:=os.Open(f.path);if e!=nil{return e};defer in.Close();_,e=io.Copy(tw,cancelReader{ctx,in});return e
  }();if e!=nil{return e};if e=a.progress(id,i+1,len(objects),"Exporting images");e!=nil{return e}
 }
 if e=tw.Close();e!=nil{return e};if e=gz.Close();e!=nil{return e};if e=tmp.Sync();e!=nil{return e};if e=tmp.Close();e!=nil{return e};if e=ctx.Err();e!=nil{return e}
 if e=os.Rename(tmp.Name(),path);e!=nil{return e}
 if _,e=a.db.Exec("UPDATE backup_jobs SET archive=? WHERE id=?",name,id);e!=nil{os.Remove(path);return e};return nil
}
func readJSONEntry(tr *tar.Reader,h *tar.Header,name string,v any)error{
 if h.Name!=name||h.Typeflag!=tar.TypeReg||h.Size<1||h.Size>1<<20{return errors.New("Invalid archive metadata")}
 data,e:=io.ReadAll(tr);if e!=nil{return e};return json.Unmarshal(data,v)
}
func (a *app) readArchive(ctx context.Context,path string,visit func(archiveImage,io.Reader)error)(archiveHeader,error){
 var manifest archiveHeader
 f,e:=os.Open(path);if e!=nil{return manifest,e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>archiveLimit+(1<<30){return manifest,errors.New("Invalid archive file")}
 gz,e:=gzip.NewReader(cancelReader{ctx,f});if e!=nil{return manifest,e};defer gz.Close()
 limited:=&io.LimitedReader{R:gz,N:archiveLimit+(1<<30)};tr:=tar.NewReader(limited)
 h,e:=tr.Next();if e!=nil{return manifest,e};if e=readJSONEntry(tr,h,"manifest.json",&manifest);e!=nil{return manifest,e}
 if manifest.FormatVersion!=2||manifest.ImageCount<0||manifest.ImageCount>archiveEntries||manifest.ImageBytes<0||manifest.ImageBytes>archiveLimit{return manifest,errors.New("Unsupported or oversized archive")}
 seen:=map[string]bool{};var size int64
 for i:=0;i<manifest.ImageCount;i++{
  if e=ctx.Err();e!=nil{return manifest,e};h,e=tr.Next();if e!=nil{return manifest,e};var v archiveImage
  if e=readJSONEntry(tr,h,"metadata.json",&v);e!=nil{return manifest,e}
  if !imageKey.MatchString(v.Key)||seen[v.Key]||v.Size<=0||v.Size>maxFile||len(v.Hash)!=64||len(v.Name)>1024||!usernamePattern.MatchString(v.Username)||(v.Source!="api"&&v.Source!="web"){return manifest,errors.New("Invalid image metadata")}
  if _,e=hex.DecodeString(v.Hash);e!=nil{return manifest,e};if _,e=time.Parse(time.RFC3339Nano,v.At);e!=nil{return manifest,e}
  ext:=map[string]string{"image/jpeg":".jpg","image/png":".png","image/gif":".gif","image/webp":".webp","image/svg+xml":".svg","image/x-icon":".ico"}[v.Mime];if ext==""||!strings.HasSuffix(v.Key,ext){return manifest,errors.New("Invalid image MIME")}
  seen[v.Key]=true;size+=v.Size;if size>archiveLimit{return manifest,errors.New("Archive size exceeds limit")}
  h,e=tr.Next();if e!=nil{return manifest,e};if h.Typeflag!=tar.TypeReg||h.Name!=v.Key||h.Size!=v.Size{return manifest,errors.New("Invalid image entry")}
  hash:=sha256.New();if e=visit(v,io.TeeReader(tr,hash));e!=nil{return manifest,e}
  if hex.EncodeToString(hash.Sum(nil))!=v.Hash{return manifest,errors.New("Image checksum mismatch")}
 }
 if size!=manifest.ImageBytes{return manifest,errors.New("Archive size mismatch")}
 if _,e=tr.Next();e!=io.EOF{return manifest,errors.New("Unexpected archive entry")}
 n,e:=io.Copy(io.Discard,limited);if e!=nil||limited.N==0||n>0{return manifest,errors.New("Invalid archive trailer")}
 return manifest,nil
}
type restoreInput struct{ ArchiveName,ConflictMode string; DryRun bool }
func (a *app) backupRestore(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 // Large authenticated transfers need a bounded deadline independent of ordinary API requests.
 rc:=http.NewResponseController(w);_ = rc.SetReadDeadline(time.Now().Add(2*time.Hour));_ = rc.SetWriteDeadline(time.Now().Add(2*time.Hour))
 if !a.rate("restore:"+a.ip(r),10,15*time.Minute){fail(w,429,"RATE_LIMIT","Too many restore requests");return}
 var b restoreInput;var path string;uploaded:=false;keep:=false
 defer func(){if uploaded&&!keep{_ = os.Remove(path)}}()
 if strings.HasPrefix(r.Header.Get("Content-Type"),"multipart/form-data"){
  r.Body=http.MaxBytesReader(w,r.Body,archiveLimit+(1<<30))
  mr,e:=r.MultipartReader();if e!=nil{bad(w,"Invalid multipart");return}
  for i:=0;;i++{
   part,e:=mr.NextPart();if e==io.EOF{break};if e!=nil||i>=4{bad(w,"Invalid multipart");return}
   switch part.FormName(){
   case "file":
    if uploaded{bad(w,"Only one archive allowed");return}
    b.ArchiveName=randomToken(16)+".phost.tar.gz";path=filepath.Join(a.dir,"backups",b.ArchiveName)
    f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{internal(w,e);return};uploaded=true
    _,e=io.Copy(f,cancelReader{r.Context(),part});ce:=f.Close();if e==nil{e=ce};if e!=nil{bad(w,"Upload failed");return}
   case "dryRun","conflictMode":
    raw,e:=io.ReadAll(io.LimitReader(part,100));if e!=nil||len(raw)>=100{bad(w,"Invalid field");return}
    if part.FormName()=="dryRun"{b.DryRun=string(raw)=="true"}else{b.ConflictMode=string(raw)}
   default:bad(w,"Invalid field");return
   };if e=part.Close();e!=nil{bad(w,"Invalid multipart");return}
  };if !uploaded{bad(w,"Archive required");return}
 }else{if !readJSON(w,r,&b){return};if !archivePattern.MatchString(b.ArchiveName)||strings.HasSuffix(b.ArchiveName,".age"){bad(w,"Use the offline restore command for encrypted site archives");return};path=filepath.Join(a.dir,"backups",b.ArchiveName)}
 if b.ConflictMode==""{b.ConflictMode="skip"};if b.ConflictMode!="skip"&&b.ConflictMode!="overwrite"{bad(w,"Invalid conflict mode");return}
 if b.DryRun{
  if !a.storageMu.TryLock(){fail(w,409,"CONFLICT","Storage busy");return};defer a.storageMu.Unlock()
  conflicts:=0;missingOwners:=map[string]bool{}
  header,e:=a.readArchive(r.Context(),path,func(v archiveImage,in io.Reader)error{
   var n int;if e:=a.db.QueryRow("SELECT COUNT(*) FROM images WHERE key=?",v.Key).Scan(&n);e!=nil{return e};conflicts+=n
   if e:=a.db.QueryRow("SELECT COUNT(*) FROM users WHERE username=?",v.Username).Scan(&n);e!=nil{return e};if n==0{missingOwners[v.Username]=true}
   _,e:=io.Copy(io.Discard,in);return e
  });if e!=nil{bad(w,"Archive validation failed");return}
  jsonOut(w,200,M{"preview":M{"imageCount":header.ImageCount,"imageBytes":header.ImageBytes,"newImages":header.ImageCount-conflicts,"conflictingImages":conflicts,"formatVersion":2,"appVersion":header.AppVersion,"createdAt":header.CreatedAt,"missingOwners":len(missingOwners),"scope":"images-and-index","targetBackendId":"local"}});return
 }
 j,e:=a.startJob("full_restore",M{"archiveName":b.ArchiveName,"conflictMode":b.ConflictMode,"scope":"images-and-index"},func(ctx context.Context,id string)error{return a.restoreArchive(ctx,id,path,b.ConflictMode)})
 if e!=nil{jobErr(w,e);return};keep=true;jsonOut(w,200,M{"job":j.response()})
}
func (a *app) restoreArchive(ctx context.Context,id,path,mode string)error{
 dir,e:=os.MkdirTemp(filepath.Join(a.dir,"staging"),"restore-");if e!=nil{return e};defer os.RemoveAll(dir)
 items:=[]restoredObject{};owners:=map[string]int64{};userBytes:=map[int64]int64{};total:=0;var bytesNeeded int64
 _,e=a.readArchive(ctx,path,func(v archiveImage,in io.Reader)error{
  total++;var owner int64
  if e:=a.db.QueryRow("SELECT id FROM users WHERE username=?",v.Username).Scan(&owner);e!=nil{return errors.New("Restore requires existing matching users")}
  owners[v.Username]=owner
  var existingOwner,oldSize int64;var backendID,mime string
  err:=a.db.QueryRow("SELECT user_id,size,backend_id,content_type FROM images WHERE key=?",v.Key).Scan(&existingOwner,&oldSize,&backendID,&mime)
  if err!=nil&&err!=sql.ErrNoRows{return err};overwrite:=err==nil
  if overwrite&&mode!="overwrite"{_,e:=io.Copy(io.Discard,in);return e}
  if overwrite&&(existingOwner!=owner||backendID!="local"||mime!=v.Mime){return errors.New("Overwrite requires the same owner, format and local storage")}
  var disk syscall.Statfs_t;if e:=syscall.Statfs(a.dir,&disk);e!=nil{return e};if int64(disk.Bavail)*int64(disk.Bsize)<v.Size{return errors.New("Insufficient disk space for restore")}
  f,e:=a.stage(in,v.Name);if e!=nil{return e};defer os.Remove(f.path)
  if f.mime!=v.Mime||f.size!=v.Size{return errors.New("Image content mismatch")}
  dest:=filepath.Join(dir,fmt.Sprint(total));if e=os.Rename(f.path,dest);e!=nil{return e}
  items=append(items,restoredObject{archiveImage:v,path:dest,width:f.width,height:f.height,overwrite:overwrite});bytesNeeded+=v.Size-oldSize;userBytes[owner]+=v.Size-oldSize;return nil
 });if e!=nil{return e}
 for owner,n:=range userBytes{if e=a.checkUserQuota(owner,n);e!=nil{return e}}
 b,e:=a.backend("local");if e!=nil{return e};if b.Quota.Valid{var used int64;if e=a.db.QueryRow("SELECT COALESCE(SUM(size),0) FROM images WHERE backend_id='local'").Scan(&used);e!=nil{return e};if bytesNeeded>0&&(used>b.Quota.Int64||bytesNeeded>b.Quota.Int64-used){return errors.New("Local quota exceeded")}}
 if e=a.progress(id,0,len(items),"Validated archive; restoring local images");e!=nil{return e}
 journalKeys:=[]string{}
 defer func(){for _,key:=range journalKeys{if e:=a.recoverLocalFile(key);e!=nil{slogImageError(e)}}}()
 for _,v:=range items{
  kind:="create";if v.overwrite{kind="replace"};stage:=kind+"-"+randomToken(16);dest:=a.imagePath(v.Key)
  if !v.overwrite{if _,e=os.Lstat(dest);!os.IsNotExist(e){return errors.New("Unindexed destination exists; audit before restoring")}}
  if e=a.beginLocalJournal(v.Key,kind,stage,v.Hash);e!=nil{return e};journalKeys=append(journalKeys,v.Key)
  if v.overwrite{if e=os.Link(dest,filepath.Join(a.dir,"staging",stage));e!=nil{return e}}
 }
 tx,e:=a.db.BeginTx(ctx,nil);if e!=nil{return e};defer tx.Rollback()
 for _,v:=range items{
  if e=ctx.Err();e!=nil{return e}
  dest:=a.imagePath(v.Key);if e=os.MkdirAll(filepath.Dir(dest),0700);e!=nil{return e}
  if v.overwrite{if e=os.Rename(v.path,dest);e!=nil{return e};if _,e=tx.Exec("UPDATE images SET original_name=?,size=? WHERE key=?",v.Name,v.Size,v.Key);e!=nil{return e}}else{
   if e=os.Link(v.path,dest);e!=nil{return e}
   if _,e=tx.Exec("INSERT INTO images(key,user_id,original_name,content_type,size,uploaded_at,source,backend_id) VALUES(?,?,?,?,?,?,?,'local')",v.Key,owners[v.Username],v.Name,v.Mime,v.Size,v.At,v.Source);e!=nil{return e}
  }
  if _,e=tx.Exec("INSERT INTO image_details(image_key,sha256,width,height) VALUES(?,?,?,?) ON CONFLICT(image_key) DO UPDATE SET sha256=excluded.sha256,width=excluded.width,height=excluded.height",v.Key,v.Hash,v.width,v.height);e!=nil{return e}
 }
 if e=ctx.Err();e!=nil{return e};if e=tx.Commit();e!=nil{return e}
 _=a.progress(id,len(items),len(items),"Restored images");return nil
}
