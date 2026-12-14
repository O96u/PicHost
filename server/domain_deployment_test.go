package main

import (
 "bytes"
 "database/sql"
 "encoding/json"
 "image/color"
 "mime/multipart"
 "net/url"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestProxyDomainsAndCache(t *testing.T){
 t.Setenv("TRUSTED_PROXY_CIDRS","10.0.0.5")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example","imageBaseUrl":"https://img.example","domainSeparation":true,"allowedRefererHosts":"blog.example"});e!=nil{t.Fatal(e)}
 gate:=newStartupGate();gate.publish(a.handler())
 key:="/images/2024/01/abc.png"
 for _,v:=range []struct{host,forward,peer,path,method,origin string;code int}{
  {"admin.example","","203.0.113.1:1234","/api/health","GET","",200},
  {"img.example","","203.0.113.1:1234","/api/startup","GET","",404},
  {"third.example","","203.0.113.1:1234","/","GET","",404},
  {"img.example","admin.example","203.0.113.1:1234","/api/health","GET","",404},
  {"internal.example","admin.example","10.0.0.5:1234","/api/health","GET","",200},
  {"internal.example","img.example","10.0.0.5:1234","/api/health","GET","",404},
  {"admin.example","","203.0.113.1:1234",key,"GET","",404},
  {"admin.example","","203.0.113.1:1234","/api/setup","POST","https://evil.example",403},
 }{
  req:=httptest.NewRequest(v.method,"http://"+v.host+v.path,strings.NewReader("{}"));req.RemoteAddr=v.peer
  req.Header.Set("X-Forwarded-Host",v.forward);req.Header.Set("X-Forwarded-Proto","https");req.Header.Set("Origin",v.origin)
  w:=httptest.NewRecorder();gate.ServeHTTP(w,req);requireCode(t,w,v.code)
  if w.Header().Get("Cache-Control")!="no-store"{t.Fatalf("non-image response cacheable: %s",v.path)}
 }
 req:=httptest.NewRequest("POST","http://admin.example/api/setup",nil);req.RemoteAddr="203.0.113.1:1234";req.Header.Set("Origin","https://admin.example")
 if !a.sameOrigin(req)||a.requestOrigin(req)!="http://admin.example"||a.browserOrigin(req)!="https://admin.example"{t.Fatal("preserved host HTTPS proxy regression")}
 req=httptest.NewRequest("GET","http://img.example"+key,nil);req.Header.Set("Referer","https://evil.example/")
 w:=httptest.NewRecorder();gate.ServeHTTP(w,req);requireCode(t,w,403)
 if w.Header().Get("Cloudflare-CDN-Cache-Control")!="no-store"||!strings.Contains(w.Header().Get("Vary"),"Referer"){t.Fatal("hotlink denial cache protection missing")}
 req=httptest.NewRequest("GET","http://img.example"+key,nil);req.Header.Set("Referer","https://admin.example/")
 w=httptest.NewRecorder();if !a.allowImage(w,req){t.Fatal("admin referer blocked")};imageCache(w)
 if w.Header().Get("Cache-Control")!="private, no-store"{t.Fatal("protected image cacheable")}
 if e=a.applyConfig(M{"domainSeparation":false});e!=nil{t.Fatal(e)}
 req=httptest.NewRequest("POST","http://nas.example/api/setup",nil);req.Header.Set("Origin","http://nas.example")
 if !a.sameOrigin(req){t.Fatal("single-domain local access blocked by canonical URL")}
 req.Header.Set("Origin","https://admin.example");if a.sameOrigin(req){t.Fatal("different request origin accepted")}
}

func TestLegacyDomainMigrationAndRecovery(t *testing.T){
 t.Setenv("SITE_BASE_URL","");t.Setenv("IMAGE_BASE_URL","");t.Setenv("LEGACY_DATA_DIR","")
 dir:=t.TempDir();items:=legacyFixture(t,dir,false)
 db,e:=sql.Open("sqlite",filepath.Join(dir,"pichost.db"));if e!=nil{t.Fatal(e)}
 for k,v:=range map[string]string{"site_base_url":"https://admin.example","image_base_url":"https://img.example","allowed_referer_hosts":"blog.example"}{if _,e=db.Exec("INSERT INTO settings VALUES(?,?,?)",k,v,now());e!=nil{t.Fatal(e)}};db.Close()
 original,e:=os.ReadFile(filepath.Join(dir,"pichost.db"));if e!=nil{t.Fatal(e)}
 target,e:=startupDataDir(dir);if e!=nil{t.Fatal(e)}
 a,e:=newApp(target);if e!=nil{t.Fatal(e)}
 if a.setting("domainSeparation","false")!="true"{t.Fatal("legacy separation lost")}
 h:=a.handler()
 for key,data:=range items{
  for _,path:=range []string{"/"+key,"/"+strings.TrimPrefix(key,"images/"),"/"+filepath.Base(key)}{
   req:=httptest.NewRequest(http.MethodGet,"https://img.example"+path,nil);req.Header.Set("Referer","https://admin.example/")
   w:=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200);if !bytes.Equal(w.Body.Bytes(),data){t.Fatal("legacy link bytes changed")}
   w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(http.MethodGet,"https://admin.example"+path,nil));requireCode(t,w,404)
  }
 }
 // The old personal token must upload through both compatibility paths and
 // return only the configured image origin, including behind an HTTPS proxy.
 for i,path:=range []string{"/api/images/upload","/api/index.php"}{
  raw:=fixturePNG(t,color.RGBA{R:uint8(40+i),G:50,B:100,A:255})
  var buf bytes.Buffer;mw:=multipart.NewWriter(&buf);part,e:=mw.CreateFormFile("image","client.png");if e!=nil{t.Fatal(e)};if _,e=part.Write(raw);e!=nil{t.Fatal(e)}
  if path=="/api/index.php"{if e=mw.WriteField("token",oldToken);e!=nil{t.Fatal(e)}}
  if e=mw.Close();e!=nil{t.Fatal(e)}
  req:=httptest.NewRequest("POST","https://admin.example"+path,&buf);req.Header.Set("Content-Type",mw.FormDataContentType())
  if path=="/api/images/upload"{req.Header.Set("Auth-Token",oldToken)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
  var response struct{URL string;Items []struct{URL,ThumbnailURL string}}
  if e=json.Unmarshal(w.Body.Bytes(),&response);e!=nil{t.Fatal(e)}
  link:=response.URL;if path=="/api/images/upload"{if len(response.Items)!=1{t.Fatal("missing upload result")};link=response.Items[0].URL
   thumb,e:=url.Parse(response.Items[0].ThumbnailURL);if e!=nil||thumb.Host!="img.example"{t.Fatal("thumbnail points to wrong host")}
   req=httptest.NewRequest("GET",thumb.String(),nil);req.Header.Set("Referer","https://admin.example/")
   w=httptest.NewRecorder();h.ServeHTTP(w,req);requireCode(t,w,200)
  }
  u,e:=url.Parse(link);if e!=nil||u.Scheme!="https"||u.Host!="img.example"{t.Fatalf("wrong upload image origin: %s",link)}
  w=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",link,nil));requireCode(t,w,200)
  if !bytes.Equal(w.Body.Bytes(),raw){t.Fatal("uploaded original changed")}
 }
 if e=a.applyConfig(M{"loginVerificationMethod":"cap","capApiEndpoint":"https://cap.example","capSecret":"recovery-secret"});e!=nil{t.Fatal(e)}
 a.db.Close()
 if e=recoverConfig(dir,true);e!=nil{t.Fatal(e)}
 if e=clearDomains(dir);e!=nil{t.Fatal(e)}
 a,e=newApp(target);if e!=nil{t.Fatal(e)};defer a.db.Close()
 if a.setting("loginVerificationMethod","")!="slider"||a.secretSetting("capSecret")!="recovery-secret"{t.Fatal("login recovery did not preserve credentials")}
 if a.setting("domainSeparation","")!="false"||a.setting("siteBaseUrl","")!=""||a.setting("imageBaseUrl","")!=""{t.Fatal("recovery did not clear domains")}
 var count int;if e=a.db.QueryRow("SELECT COUNT(*) FROM images").Scan(&count);e!=nil||count!=len(items)+2{t.Fatal("recovery changed image index")}
 after,e:=os.ReadFile(filepath.Join(dir,"pichost.db"));if e!=nil||!bytes.Equal(original,after){t.Fatal("legacy source changed")}
 empty:=t.TempDir();if e=clearDomains(empty);e==nil{t.Fatal("recovery initialized empty directory")}
 if _,e=os.Stat(filepath.Join(empty,"pichost-v2.db"));!os.IsNotExist(e){t.Fatal("recovery created database")}
}
