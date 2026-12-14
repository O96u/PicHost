package main

import (
 "database/sql"
 "errors"
 "fmt"
 "net/url"
 "os"
 "path/filepath"
)

// This is a local administrative recovery command only. It must never
// initialize a database or migrate the old data as a side effect.
func clearDomainsCommand(args []string)error{
 if len(args)>2{return errors.New("Usage: pichost clear-domains [DATA_DIRECTORY]")}
 dir:=os.Getenv("DATA_DIR");if dir==""{dir="./data"};if len(args)==2{dir=args[1]}
 return clearDomains(dir)
}
func clearDomains(dir string)error{return recoverConfig(dir,false)}
func recoverConfig(dir string,login bool)error{
 dir,e:=filepath.Abs(dir);if e!=nil{return e}
 root,e:=existingCurrent(dir);if e!=nil{return e}
 child:=filepath.Join(dir,"current");nested:=migratedCurrent(child)
 if root&&nested{return errors.New("Multiple databases; specify the active data directory")}
 if nested{dir=child}else if !root{return errors.New("No existing current database; no changes made")}
 u:=url.URL{Scheme:"file",Path:filepath.ToSlash(filepath.Join(dir,"pichost-v2.db")),RawQuery:"mode=rw"}
 db,e:=sql.Open("sqlite",u.String());if e!=nil{return e};defer db.Close()
 tx,e:=db.Begin();if e!=nil{return e};defer tx.Rollback()
 changes:=map[string]string{"siteBaseUrl":"","imageBaseUrl":"","domainSeparation":"false","cdnRoutes":"[]","cdnPurgeConfig":""};if login{changes=map[string]string{"loginVerificationMethod":"slider"}}
 for k,v:=range changes{if _,e=tx.Exec(settingSQL,k,v);e!=nil{return e}}
 if !login{
  // Old databases may not yet have the optional queue table.
  var exists int;if e=tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='cdn_purge_queue'").Scan(&exists);e!=nil{return e}
  if exists!=0{if _,e=tx.Exec("DELETE FROM cdn_purge_queue");e!=nil{return e}}
 }
 if e=tx.Commit();e!=nil{return e}
 if login{fmt.Println("Login verification reset to slider. Saved provider credentials retained.");return nil}
 fmt.Println("Domain separation disabled and saved domain URLs cleared. Review optional SITE_BASE_URL before restarting.")
 return nil
}
