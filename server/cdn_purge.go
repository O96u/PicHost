package main

import(
 "bytes"
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
)

type cdnPurgeConfig struct{
 Provider string `json:"provider"`
 ZoneID string `json:"zoneId"`
 AccessID string `json:"accessId"`
 Secret string `json:"secret"`
 Endpoint string `json:"endpoint"`
}
var cdnZonePattern=regexp.MustCompile("^[a-zA-Z0-9_-]{1,100}$")
var cdnCFZonePattern=regexp.MustCompile("^[a-fA-F0-9]{32}$")
func(a *app) cdnPurgeConfigs()map[string]cdnPurgeConfig{
 out:=map[string]cdnPurgeConfig{};_ = json.Unmarshal([]byte(a.secretSetting("cdnPurgeConfig")),&out);if out==nil{return map[string]cdnPurgeConfig{}};return out
}
func validatePurgeConfig(c cdnPurgeConfig)error{
 if c.Secret==""||len(c.Secret)>4096||strings.ContainsAny(c.Secret,"\r\n"){return errors.New("A valid API secret is required")}
 switch c.Provider{
 case "cloudflare":if !cdnCFZonePattern.MatchString(c.ZoneID){return errors.New("Cloudflare Zone ID must contain 32 hexadecimal characters")}
 case "edgeone","tencent-cdn":if !cdnZonePattern.MatchString(c.AccessID)||c.Provider=="edgeone"&&!cdnZonePattern.MatchString(c.ZoneID){return errors.New("SecretId and valid Zone ID required")}
 case "webhook":if !validCDNHTTPS(c.Endpoint,true){return errors.New("Webhook must be a public HTTPS endpoint without credentials or query")}
 default:return errors.New("Unsupported purge adapter")
 };return nil
}
func(a *app) cdnPurgeAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 if r.Method=="PATCH"{
  var b struct{Origin string;cdnPurgeConfig};if !readJSON(w,r,&b){return}
  a.configMu.Lock();defer a.configMu.Unlock();a.storageMu.Lock();defer a.storageMu.Unlock()
  if a.require(w,r,false,false,true)==nil{return}
  if !a.savedCDN(b.Origin){bad(w,"Save the CDN route first");return}
  all:=a.cdnPurgeConfigs();old:=all[b.Origin];c:=b.cdnPurgeConfig
  if c.Provider=="none"||c.Provider==""{delete(all,b.Origin)}else{
   if c.Secret==""&&c.Provider==old.Provider{c.Secret=old.Secret}
   if e:=validatePurgeConfig(c);e!=nil{bad(w,e.Error());return};all[b.Origin]=c
  }
  value:="";if len(all)>0{raw,_:=json.Marshal(all);sealed,e:=a.seal("setting:cdnPurgeConfig",string(raw));if e!=nil{internal(w,e);return};value=sealed}
  tx,e:=a.db.Begin();if e!=nil{internal(w,e);return};defer tx.Rollback()
  if _,e=tx.Exec(settingSQL,"cdnPurgeConfig",value);e!=nil{internal(w,e);return}
  if _,e=tx.Exec("DELETE FROM cdn_purge_accepted WHERE origin=?",b.Origin);e!=nil{internal(w,e);return}
  if len(all)==0{if _,e=tx.Exec("DELETE FROM cdn_purge_queue");e!=nil{internal(w,e);return}}
  if e=tx.Commit();e!=nil{internal(w,e);return}
 }
 all:=a.cdnPurgeConfigs();for origin,c:=range all{if !a.savedCDN(origin){delete(all,origin);continue};c.Secret="";all[origin]=c}
 var pending,failed int
 if e:=a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(CASE WHEN attempts>0 THEN 1 ELSE 0 END),0) FROM cdn_purge_queue").Scan(&pending,&failed);e!=nil{internal(w,e);return}
 jsonOut(w,200,M{"configs":all,"routes":a.cdnRoutes(),"pending":pending,"failed":failed})
}
func cdnSHA(s []byte)string{sum:=sha256.Sum256(s);return hex.EncodeToString(sum[:])}
func cdnHMAC(key []byte,msg string)[]byte{h:=hmac.New(sha256.New,key);_,_=h.Write([]byte(msg));return h.Sum(nil)}
func tencentPurgeRequest(ctx context.Context,c cdnPurgeConfig,urls []string,at time.Time)(*http.Request,error){
 service,action,version:="cdn","PurgeUrlsCache","2018-06-06";payload:=M{"Urls":urls}
 if c.Provider=="edgeone"{service,action,version="teo","CreatePurgeTask","2022-09-01";payload=M{"ZoneId":c.ZoneID,"Type":"purge_url","Targets":urls}}
 host:=service+".tencentcloudapi.com";body,_:=json.Marshal(payload);contentType:="application/json; charset=utf-8"
 date:=at.UTC().Format("2006-01-02");timestamp:=strconv.FormatInt(at.Unix(),10);scope:=date+"/"+service+"/tc3_request"
 canonical:="POST\n/\n\ncontent-type:"+contentType+"\nhost:"+host+"\n\ncontent-type;host\n"+cdnSHA(body)
 toSign:="TC3-HMAC-SHA256\n"+timestamp+"\n"+scope+"\n"+cdnSHA([]byte(canonical))
 signing:=cdnHMAC(cdnHMAC(cdnHMAC([]byte("TC3"+c.Secret),date),service),"tc3_request")
 signature:=hex.EncodeToString(cdnHMAC(signing,toSign))
 req,e:=http.NewRequestWithContext(ctx,"POST","https://"+host+"/",bytes.NewReader(body));if e!=nil{return nil,e}
 req.Header.Set("Content-Type",contentType);req.Header.Set("X-TC-Action",action);req.Header.Set("X-TC-Version",version);req.Header.Set("X-TC-Timestamp",timestamp)
 req.Header.Set("Authorization","TC3-HMAC-SHA256 Credential="+c.AccessID+"/"+scope+", SignedHeaders=content-type;host, Signature="+signature)
 return req,nil
}
func purgeCDN(ctx context.Context,client *http.Client,c cdnPurgeConfig,urls []string)error{
 if e:=validatePurgeConfig(c);e!=nil{return e}
 var req *http.Request;var e error
 switch c.Provider{
 case "cloudflare","webhook":
  target:=c.Endpoint;payload:=M{"urls":urls}
  if c.Provider=="cloudflare"{target="https://api.cloudflare.com/client/v4/zones/"+c.ZoneID+"/purge_cache";payload=M{"files":urls}}
  body,_:=json.Marshal(payload);req,e=http.NewRequestWithContext(ctx,"POST",target,bytes.NewReader(body));if e==nil{req.Header.Set("Content-Type","application/json");req.Header.Set("Authorization","Bearer "+c.Secret)}
 case "edgeone","tencent-cdn":req,e=tencentPurgeRequest(ctx,c,urls,time.Now())
 }
 if e!=nil||req==nil{return errors.New("Cannot build purge request")}
 res,e:=client.Do(req);if e!=nil{return errors.New("Purge connection failed")};defer res.Body.Close()
 if res.StatusCode<200||res.StatusCode>=300{return fmt.Errorf("Purge HTTP %d",res.StatusCode)}
 if c.Provider=="edgeone"||c.Provider=="tencent-cdn"{
  var v struct{Response struct{Error *struct{Code string};JobID string `json:"JobId"`;TaskID string `json:"TaskId"`}}
  if json.NewDecoder(io.LimitReader(res.Body,65536)).Decode(&v)!=nil||v.Response.Error!=nil||v.Response.JobID==""&&v.Response.TaskID==""{return errors.New("Provider did not accept purge")}
 }else{var v struct{Success bool};if json.NewDecoder(io.LimitReader(res.Body,65536)).Decode(&v)!=nil||!v.Success{return errors.New("Provider did not accept purge")}}
 return nil
}
type purgeEntry struct{path,generation string;attempts int}
func(a *app) processCDNPurges(ctx context.Context){a.processCDNPurgesWithClient(ctx,cdnHTTP)}
func(a *app) processCDNPurgesWithClient(ctx context.Context,client *http.Client){
 all:=a.cdnPurgeConfigs();routes:=map[string]cdnPurgeConfig{}
 for _,route:=range a.cdnRoutes(){if c,ok:=all[route.Origin];ok{routes[route.Origin]=c}}
 rows,e:=a.db.QueryContext(ctx,"SELECT path,generation,attempts FROM cdn_purge_queue WHERE next_at<=? ORDER BY next_at,path LIMIT 20",time.Now().Unix());if e!=nil{return}
 entries:=[]purgeEntry{};for rows.Next(){var v purgeEntry;if rows.Scan(&v.path,&v.generation,&v.attempts)!=nil{rows.Close();return};entries=append(entries,v)};rows.Close()
 if len(entries)==0{return}
 ok:=len(routes)>0
 for origin,c:=range routes{
  if ctx.Err()!=nil{return}
  urls:=[]string{};batch:=[]purgeEntry{}
  for _,v:=range entries{
   var accepted int
   if e=a.db.QueryRowContext(ctx,"SELECT COUNT(*) FROM cdn_purge_accepted WHERE path=? AND generation=? AND origin=?",v.path,v.generation,origin).Scan(&accepted);e!=nil{ok=false;continue}
   if accepted==0{urls=append(urls,origin+v.path);batch=append(batch,v)}
  }
  if len(urls)==0{continue}
  if purgeCDN(ctx,client,c,urls)!=nil{ok=false;continue}
  // Record only the generation actually sent; a concurrent image mutation
  // must remain queued even after the provider accepts an older generation.
  for _,v:=range batch{
   if _,e=a.db.Exec("INSERT OR IGNORE INTO cdn_purge_accepted(path,generation,origin) SELECT path,generation,? FROM cdn_purge_queue WHERE path=? AND generation=?",origin,v.path,v.generation);e!=nil{ok=false}
  }
 }
 for _,v:=range entries{
  if ctx.Err()!=nil{return}
  if ok{_,_=a.db.Exec("DELETE FROM cdn_purge_queue WHERE path=? AND generation=?",v.path,v.generation)}else{
   delay:=int64(30)<<min(v.attempts,7);_,_=a.db.Exec("UPDATE cdn_purge_queue SET attempts=attempts+1,next_at=? WHERE path=? AND generation=?",time.Now().Unix()+delay,v.path,v.generation)
  }
 }
}
func(a *app) cdnMaintenance(ctx context.Context){
 ticker:=time.NewTicker(15*time.Second);defer ticker.Stop()
 for{a.processCDNPurges(ctx);select{case <-ctx.Done():return;case <-ticker.C:}}
}
