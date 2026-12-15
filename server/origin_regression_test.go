package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestOriginProxyRegression(t *testing.T) {
 t.Setenv("TRUSTED_PROXY_CIDRS","10.0.0.5")
 t.Setenv("SITE_BASE_URL","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 for _,v:=range []struct{name,host,origin,site,peer,forward,proto string; want bool}{
  {"LAN","10.10.110.4:6892","http://10.10.110.4:6892","same-origin","10.0.0.2","","",true},
  {"Fonu","s.example:8015","https://s.example:8015","same-origin","10.0.0.2","","",true},
  {"foreign-host","s.example:8015","https://evil.example:8015","same-origin","10.0.0.2","","",false},
  {"foreign-port","s.example:8015","https://s.example:8016","same-origin","10.0.0.2","","",false},
  {"cross-site","s.example:8015","https://s.example:8015","cross-site","10.0.0.2","","",false},
  {"same-site","s.example:8015","https://s.example:8015","same-site","10.0.0.2","","",false},
  {"untrusted-forward","internal:6892","https://s.example:8015","same-origin","10.0.0.2","s.example:8015","https",false},
  {"trusted-forward","internal:6892","https://s.example:8015","same-origin","10.0.0.5","s.example:8015","https",true},
  {"trusted-http","internal:6892","https://s.example:8015","same-origin","10.0.0.5","s.example:8015","http",false},
  {"no-metadata","s.example:8015","https://s.example:8015","","10.0.0.2","","",false},
  {"null-origin","s.example:8015","null","same-origin","10.0.0.2","","",false},
  {"default-port","s.example:80","http://s.example","same-origin","10.0.0.2","","",true},
 }{
  t.Run(v.name,func(t *testing.T){
   r:=httptest.NewRequest("POST","http://"+v.host+"/api/auth/login",strings.NewReader("{}"));r.RemoteAddr=v.peer+":12345"
   r.Header.Set("Origin",v.origin);r.Header.Set("Sec-Fetch-Site",v.site);r.Header.Set("X-Forwarded-Host",v.forward);r.Header.Set("X-Forwarded-Proto",v.proto)
   if got:=a.sameOrigin(r);got!=v.want{t.Fatalf("sameOrigin=%v want %v",got,v.want)}
   w:=httptest.NewRecorder();a.handler().ServeHTTP(w,r)
   if !v.want&&w.Code!=403||v.want&&w.Code==403{t.Fatalf("status=%d body=%s",w.Code,w.Body.String())}
  })
 }
}
func TestOriginTokenAndCaptchaRegression(t *testing.T){
 t.Setenv("TRUSTED_PROXY_CIDRS","")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if a.verifyLogin(httptest.NewRequest("POST","http://nas/api/auth/login",nil),authBody{}){t.Fatal("default captcha disabled")}
 if e=a.applyConfig(M{"loginVerificationMethod":"none"});e!=nil{t.Fatal(e)}
 if !a.verifyLogin(httptest.NewRequest("POST","http://nas/api/auth/login",nil),authBody{}){t.Fatal("none mode not accepted")}
 h:=a.handler()
 for _,v:=range []struct{method,path,token string;status int}{
  {"POST","/api/auth/login","invalid",403},
  {"PATCH","/api/settings","invalid",403},
  {"DELETE","/api/images","invalid",401},
  {"DELETE","/api/images","",403},
  {"POST","/api/images/upload","invalid",401},
 }{
  r:=httptest.NewRequest(v.method,"http://nas"+v.path,strings.NewReader("{}"))
  r.Header.Set("Origin","https://foreign.example");r.Header.Set("Sec-Fetch-Site","cross-site");r.Header.Set("Auth-Token",v.token)
  r.AddCookie(&http.Cookie{Name:sessionCookie,Value:"invalid"})
  w:=httptest.NewRecorder();h.ServeHTTP(w,r);requireCode(t,w,v.status)
 }
}
