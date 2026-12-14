package main
import("context";"encoding/json";"io";"net/http";"strings";"testing";"time")
func TestCDNPurgeAdapters(t *testing.T){
 client:=&http.Client{Transport:cdnRoundTrip(func(r *http.Request)(*http.Response,error){
  body,_:=io.ReadAll(r.Body);out:=""
  switch r.URL.Host{
  case "api.cloudflare.com":if r.Header.Get("Authorization")!="Bearer secret"||!strings.Contains(string(body),"files"){t.Fatal("wrong cloudflare request")};out=`{"success":true}`
  case "teo.tencentcloudapi.com":if !strings.HasPrefix(r.Header.Get("Authorization"),"TC3-HMAC-SHA256 ")||r.Header.Get("X-TC-Action")!="CreatePurgeTask"{t.Fatal("wrong Tencent request")};out=`{"Response":{"JobId":"id"}}`
  case "cdn.tencentcloudapi.com":out=`{"Response":{"TaskId":"id"}}`
  case "hook.example":out=`{"success":true}`
  default:t.Fatal("unexpected endpoint")
  };return &http.Response{StatusCode:200,Body:io.NopCloser(strings.NewReader(out)),Header:make(http.Header)},nil
 })}
 for _,c:=range []cdnPurgeConfig{{Provider:"cloudflare",ZoneID:strings.Repeat("a",32),Secret:"secret"},{Provider:"edgeone",ZoneID:"zone-test",AccessID:"id",Secret:"secret"},{Provider:"tencent-cdn",AccessID:"id",Secret:"secret"},{Provider:"webhook",Endpoint:"https://hook.example/purge",Secret:"secret"}}{if e:=purgeCDN(context.Background(),client,c,[]string{"https://cdn.example/images/abc.png"});e!=nil{t.Fatal(e)}}
 r,e:=tencentPurgeRequest(context.Background(),cdnPurgeConfig{Provider:"edgeone",ZoneID:"zone-test",AccessID:"id",Secret:"secret"},[]string{"https://cdn.example/images/a.png"},time.Unix(1700000000,0));if e!=nil||!strings.Contains(r.Header.Get("Authorization"),"/teo/tc3_request"){t.Fatal("signature scope")}
}
func TestCDNPurgeQueue(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"cdnRoutes":[]cdnRoute{{Name:"CDN",Origin:"https://cdn.example",Enabled:true}}});e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(map[string]cdnPurgeConfig{"https://cdn.example":{Provider:"cloudflare",ZoneID:strings.Repeat("a",32),Secret:"secret"}});sealed,e:=a.seal("setting:cdnPurgeConfig",string(raw));if e!=nil{t.Fatal(e)};if _,e=a.db.Exec(settingSQL,"cdnPurgeConfig",sealed);e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO users(id,username,password_hash,role) VALUES(1,'tester','x','admin')");e!=nil{t.Fatal(e)}
 key:="images/2026/01/abc.png";if _,e=a.db.Exec("INSERT INTO images(key,user_id,original_name,content_type,size,uploaded_at,source) VALUES(?,1,'a.png','image/png',1,?,'web')",key,now());e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO image_details(image_key,sha256) VALUES(?,?)",key,strings.Repeat("a",64));e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("UPDATE image_details SET sha256=? WHERE image_key=?",strings.Repeat("b",64),key);e!=nil{t.Fatal(e)}
 var n int;if e=a.db.QueryRow("SELECT COUNT(*) FROM cdn_purge_queue").Scan(&n);e!=nil||n!=3{t.Fatalf("queue count %d: %v",n,e)}
}

func TestCDNPurgeRetryPerRoute(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 routes:=[]cdnRoute{{Name:"A",Origin:"https://a.example",Enabled:true},{Name:"B",Origin:"https://b.example",Enabled:true}}
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"cdnRoutes":routes});e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(map[string]cdnPurgeConfig{"https://a.example":{Provider:"webhook",Endpoint:"https://a-hook.example/purge",Secret:"secret-a"},"https://b.example":{Provider:"webhook",Endpoint:"https://b-hook.example/purge",Secret:"secret-b"}})
 sealed,e:=a.seal("setting:cdnPurgeConfig",string(raw));if e!=nil{t.Fatal(e)};if _,e=a.db.Exec(settingSQL,"cdnPurgeConfig",sealed);e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("INSERT INTO cdn_purge_queue(path,generation) VALUES('/images/2026/01/abc.png','first')");e!=nil{t.Fatal(e)}
 calls:=map[string]int{};client:=&http.Client{Transport:cdnRoundTrip(func(r *http.Request)(*http.Response,error){
  calls[r.URL.Host]++;status:=200;body:=`{"success":true}`
  if r.URL.Host=="b-hook.example"&&calls[r.URL.Host]==1{status=429;body=`{"success":false}`}
  return &http.Response{StatusCode:status,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header)},nil
 })}
 a.processCDNPurgesWithClient(context.Background(),client)
 var n,attempts int;if e=a.db.QueryRow("SELECT COUNT(*),MAX(attempts) FROM cdn_purge_queue").Scan(&n,&attempts);e!=nil||n!=1||attempts!=1{t.Fatal("failed queue entry lost")}
 if _,e=a.db.Exec("UPDATE cdn_purge_queue SET next_at=0");e!=nil{t.Fatal(e)}
 a.processCDNPurgesWithClient(context.Background(),client)
 if calls["a-hook.example"]!=1||calls["b-hook.example"]!=2{t.Fatalf("unexpected repeat purge: %v",calls)}
 if e=a.db.QueryRow("SELECT COUNT(*) FROM cdn_purge_queue").Scan(&n);e!=nil||n!=0{t.Fatal("successful queue not cleared")}
 if e=a.applyConfig(M{"cdnRoutes":routes[:1]});e!=nil{t.Fatal(e)}
 if _,ok:=a.cdnPurgeConfigs()["https://b.example"];ok{t.Fatal("removed route retained credentials")}
 if e=a.applyConfig(M{"cdnRoutes":[]cdnRoute{}});e!=nil{t.Fatal(e)}
 if a.secretSetting("cdnPurgeConfig")!=""{t.Fatal("last credential not removed")}
}
