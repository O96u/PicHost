package main
import (
 "context"
 "database/sql"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
)
var journalStage=regexp.MustCompile("^(delete|replace|create)-[a-f0-9]{32}$")
func(a *app) beginLocalJournal(key,kind,stage,hash string)error{
 if !imageKey.MatchString(key)||!journalStage.MatchString(stage){return errors.New("Invalid journal path")}
 _,e:=a.db.Exec("INSERT INTO local_file_journal(image_key,kind,stage_name,new_hash) VALUES(?,?,?,?)",key,kind,stage,hash);return e
}
func(a *app) recoverLocalFiles()error{
 rows,e:=a.db.Query("SELECT image_key FROM local_file_journal ORDER BY image_key");if e!=nil{return e};keys:=[]string{}
 for rows.Next(){var key string;if e=rows.Scan(&key);e!=nil{rows.Close();return e};keys=append(keys,key)};e=rows.Err();rows.Close();if e!=nil{return e}
 for _,key:=range keys{if e=a.recoverLocalFile(key);e!=nil{return e}};return nil
}
func(a *app) recoverLocalFile(key string)error{
 var kind,stage,newHash string
 e:=a.db.QueryRow("SELECT kind,stage_name,new_hash FROM local_file_journal WHERE image_key=?",key).Scan(&kind,&stage,&newHash);if e==sql.ErrNoRows{return nil};if e!=nil{return e}
 if !imageKey.MatchString(key)||!journalStage.MatchString(stage){return errors.New("Unsafe journal path")}
 dest:=a.imagePath(key);old:=filepath.Join(a.dir,"staging",stage)
 oldStat,e:=os.Lstat(old);if e!=nil&&!os.IsNotExist(e){return e};exists:=e==nil;if exists&&!oldStat.Mode().IsRegular(){return errors.New("Invalid journal file")}
 var id,hash string
 e=a.db.QueryRow("SELECT i.backend_id,COALESCE(d.sha256,'') FROM images i LEFT JOIN image_details d ON d.image_key=i.key WHERE i.key=?",key).Scan(&id,&hash)
 if e!=nil&&e!=sql.ErrNoRows{return e};indexed:=e==nil
 if indexed&&id!="local"{return errors.New("Journal storage mapping changed")}
 if kind=="create"{
  f,e:=os.Open(dest);if e==nil{st,err:=f.Stat();if err!=nil||!st.Mode().IsRegular()||st.Size()>maxFile{f.Close();return errors.New("Invalid created file")};got,err:=hashCopy(context.Background(),io.Discard,f,st.Size());f.Close();if err!=nil||got!=newHash{return errors.New("Create journal checksum mismatch")};if !indexed{if e=os.Remove(dest);e!=nil{return e}}else if hash!=newHash{return errors.New("Create journal index mismatch")}}else if !os.IsNotExist(e)||indexed{return errors.New("Create journal file missing")}
 }else if exists{
  switch kind{
  case "delete":
   if indexed{if _,e=os.Lstat(dest);!os.IsNotExist(e){return errors.New("Delete journal conflict; manual recovery required")};if e=os.Rename(old,dest);e!=nil{return e}}else if e=os.Remove(old);e!=nil{return e}
  case "replace":
   if !indexed{return errors.New("Replacement index missing")}
   if hash==newHash&&len(newHash)==64{
    f,e:=os.Open(dest);if e!=nil{return e};st,e:=f.Stat();if e!=nil||st.Size()>maxFile{f.Close();return errors.New("Invalid replacement file")}
    got,e:=hashCopy(context.Background(),io.Discard,f,st.Size());f.Close();if e!=nil||got!=newHash{return errors.New("Replacement journal checksum mismatch")}
    if e=os.Remove(old);e!=nil{return e}
   }else if e=os.Rename(old,dest);e!=nil{return e}
  default:return errors.New("Unknown journal operation")
  }
 }
 _,e=a.db.Exec("DELETE FROM local_file_journal WHERE image_key=?",key);return e
}
