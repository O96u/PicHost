package main

import (
 "net/http"
 "net/http/httptest"
 "strconv"
 "strings"
 "testing"
)

func documentRequest(method,target string)*http.Request{
 r:=httptest.NewRequest(method,target,nil)
 r.Header.Set("Accept","text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
 r.Header.Set("Accept-Language","zh-CN,zh;q=0.9,en;q=0.8")
 r.Header.Set("Sec-Fetch-Dest","document")
 return r
}

func TestDocumentErrorStatuses(t *testing.T){
 for _,status:=range []int{403,404,429,500,503}{
  for _,method:=range []string{"GET","HEAD"}{
   t.Run(strconv.Itoa(status)+method,func(t *testing.T){
    r:=documentRequest(method,"https://image.example/private-admin")
    w:=httptest.NewRecorder()
    wrapped:=&documentErrorWriter{ResponseWriter:w,request:r}
    wrapped.Header().Set("Content-Length","99999")
    wrapped.Header().Set("ETag","stale")
    wrapped.Header().Set("Retry-After","7")
    fail(wrapped,status,"INTERNAL_TEST","private-admin.example secret-token")
    requireCode(t,w,status)
    if w.Header().Get("Content-Type")!="text/html; charset=utf-8"||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("Content-Security-Policy")==""||w.Header().Get("X-Robots-Tag")==""||w.Header().Get("Retry-After")!="7"||w.Header().Get("ETag")!=""||w.Header().Get("Content-Length")!=""{t.Fatalf("unexpected error headers: %v",w.Header())}
    body:=w.Body.String()
    if method=="HEAD"{if body!=""{t.Fatal("HEAD response has body")};return}
    if !strings.Contains(body,"<!doctype html>")||!strings.Contains(body,`lang="zh-CN"`)||!strings.Contains(body,strconv.Itoa(status))||strings.Contains(body,"secret-token")||strings.Contains(body,"private-admin")||strings.Contains(body,"INTERNAL_TEST")||strings.Contains(body,"<script")||strings.Contains(body,"href="){t.Fatalf("invalid error document: %s",body)}
   })
  }
 }
 r:=documentRequest("GET","https://image.example/")
 r.Header.Set("Accept-Language","en-US,en;q=0.9,zh;q=0.5")
 w:=httptest.NewRecorder();writeErrorHTML(w,r,404)
 if !strings.Contains(w.Body.String(),"Page not found")||!strings.Contains(w.Body.String(),`lang="en"`){t.Fatal("English localization missing")}
}

func TestErrorNegotiation(t *testing.T){
 for _,v:=range []struct{method,path,accept,dest string;want bool}{
  {"GET","/","text/html","document",true},
  {"HEAD","/settings","text/html","",true},
  {"GET","/api","text/html","document",true},
  {"GET","/api/","text/html","document",true},
  {"GET","/api/unknown","text/html","document",false},
  {"POST","/","text/html","document",false},
  {"GET","/","application/json","",false},
  {"GET","/","*/*","",false},
  {"GET","/","text/html;q=0,*/*","",false},
  {"GET","/","text/html","empty",false},
  {"GET","/images/missing.png","text/html","document",false},
  {"GET","/thumb/images/missing.png","text/html","document",false},
  {"GET","/_nuxt/missing","text/html","document",false},
  {"GET","/favicon.png","text/html","document",false},
  {"GET","/_pichost/cdn-probe","text/html","document",false},
 }{
  r:=httptest.NewRequest(v.method,v.path,nil);r.Header.Set("Accept",v.accept);r.Header.Set("Sec-Fetch-Dest",v.dest)
  if got:=wantsErrorHTML(r);got!=v.want{t.Fatalf("%+v got %v",v,got)}
 }
 r:=documentRequest("GET","/");r.Header.Set("Auth-Token","test");if wantsErrorHTML(r){t.Fatal("token client negotiated HTML")}
}

func TestDomainErrorDocumentsAndAPIContracts(t *testing.T){
 t.Setenv("TRUSTED_PROXY_CIDRS","")
 t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if e=a.applyConfig(M{"siteBaseUrl":"https://admin.example:8015","imageBaseUrl":"https://image.example:8015","domainSeparation":true});e!=nil{t.Fatal(e)}
 h:=a.handler()
 for _,p:=range []string{"/","/gallery","/api","/api/","/unknown"}{
  w:=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://image.example:8015"+p));requireCode(t,w,404)
  if !strings.Contains(w.Body.String(),"<!doctype html>")||strings.Contains(w.Body.String(),"admin.example")||strings.Contains(w.Body.String(),"Not available on this host"){t.Fatalf("domain error exposed internals: %s",w.Body.String())}
 }
 for _,p:=range []string{"/","/gallery","/settings","/account/password","/api","/api/","/setup"}{
  w:=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://admin.example:8015"+p));requireCode(t,w,200)
 }
 w:=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://admin.example:8015/not-a-route"));requireCode(t,w,404)
 if !strings.Contains(w.Body.String(),"<!doctype html>"){t.Fatal("unknown SPA route did not return HTML 404")}
 w=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://image.example:8015/api/auth/status"));requireCode(t,w,404)
 if !strings.Contains(w.Header().Get("Content-Type"),"application/json")||!strings.Contains(w.Body.String(),"NOT_FOUND"){t.Fatal("API contract changed")}
 w=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://image.example:8015/images/2026/01/00000000000000000000000000000001.png"));requireCode(t,w,404)
 if strings.Contains(w.Header().Get("Content-Type"),"text/html"){t.Fatal("image response converted to HTML")}
 w=httptest.NewRecorder();h.ServeHTTP(w,documentRequest("GET","https://admin.example:8015/_nuxt/missing.js"));requireCode(t,w,404)
 if strings.Contains(w.Header().Get("Content-Type"),"text/html"){t.Fatal("static asset converted to HTML")}
}

func TestFailedStartupErrorDocument(t *testing.T){
 g:=newStartupGate();g.setStage("failed")
 w:=httptest.NewRecorder();g.ServeHTTP(w,documentRequest("GET","/"));requireCode(t,w,503)
 if !strings.Contains(w.Body.String(),"服务暂不可用")||w.Header().Get("Retry-After")!="3"{t.Fatal("startup error document missing")}
 w=httptest.NewRecorder();g.ServeHTTP(w,documentRequest("GET","/api/health"));requireCode(t,w,503)
 if !strings.Contains(w.Body.String(),"STARTUP_PENDING"){t.Fatal("startup API changed")}
 g.setStage("images");w=httptest.NewRecorder();g.ServeHTTP(w,documentRequest("GET","/"));requireCode(t,w,503)
 if !strings.Contains(w.Body.String(),"function poll"){t.Fatal("migration progress page lost")}
}

func TestDocumentWriterPassThrough(t *testing.T){
 for _,status:=range []int{200,302,400,401,405}{
  w:=httptest.NewRecorder();wrapped:=&documentErrorWriter{ResponseWriter:w,request:documentRequest("GET","/")}
  wrapped.Header().Set("Content-Type","text/plain");wrapped.WriteHeader(status);_,_=wrapped.Write([]byte("original"))
  requireCode(t,w,status);if w.Body.String()!="original"||w.Header().Get("Content-Type")!="text/plain"{t.Fatal("non-target status changed")}
 }
}
