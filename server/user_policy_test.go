package main
import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "image/color"
 "net/http/httptest"
 "os"
 "testing"
)
func TestUserPolicy(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close();h:=a.handler()
 w:=invoke(h,"POST","/api/setup",`{"username":"admin","password":"test-password"}`,nil);requireCode(t,w,200);admin:=w.Result().Cookies()[0]
 requireCode(t,invoke(h,"PATCH","/api/settings",`{"defaultUserQuotaMiB":2}`,admin),200)
 requireCode(t,invoke(h,"POST","/api/admin/users",`{"username":"person","password":"test-password","role":"user"}`,admin),200)
 p,e:=a.policy(2);if e!=nil||p.Quota!=2<<20{t.Fatalf("default quota missing: %+v %v",p,e)}
 u:=&user{ID:2,Username:"person",Role:"user"}
 s:=httptest.NewRecorder();if e=a.createSession(s,httptest.NewRequest("GET","/",nil),u);e!=nil{t.Fatal(e)};c:=s.Result().Cookies()[0]
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"upload"}`,c);requireCode(t,w,200)
 var token struct{APIUploadToken string};if e=json.Unmarshal(w.Body.Bytes(),&token);e!=nil||token.APIUploadToken==""{t.Fatal("missing token")}
 requireCode(t,invoke(h,"PATCH","/api/user/api-token",`{"scope":"manage"}`,c),200)
 if a.token(token.APIUploadToken,false)==nil{t.Fatal("scope update failed")}
 requireCode(t,invoke(h,"DELETE","/api/user/api-token","",c),200);if a.token(token.APIUploadToken,true)!=nil{t.Fatal("revoked token accepted")}
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"manage"}`,c);requireCode(t,w,200);_ = json.Unmarshal(w.Body.Bytes(),&token)
 raw:=fixturePNG(t,color.White);f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 if e=a.applyConfig(M{"deduplicateImages":false});e!=nil{t.Fatal(e)}
 if _,e=a.db.Exec("UPDATE user_policies SET quota_bytes=? WHERE user_id=2",f.size);e!=nil{t.Fatal(e)}
 i,_,e:=a.storeImage(context.Background(),f,u,"web",nil);if e!=nil{t.Fatal(e)}
 if n,_:=a.removeImage(u,i.Key);n!=200{t.Fatal("trash failed")}
 f,e=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 if _,_,e=a.storeImage(context.Background(),f,u,"web",nil);!errors.Is(e,errQuota){t.Fatalf("trash bypassed quota: %v",e)}
 if _,_,e=a.storeImageTo(context.Background(),f,u,"web",nil,"unknown");!errors.Is(e,errStorageDenied){t.Fatalf("unauthorized storage: %v",e)}
 requireCode(t,invoke(h,"PATCH","/api/admin/users/2",`{"disabled":true}`,admin),200)
 requireCode(t,invoke(h,"GET","/api/auth/me","",c),401);if a.token(token.APIUploadToken,true)!=nil{t.Fatal("disabled token accepted")}
 if _,_,e=a.storeImage(context.Background(),f,u,"web",nil);!errors.Is(e,errStorageDenied){t.Fatalf("disabled upload: %v",e)}
 requireCode(t,invoke(h,"PATCH","/api/admin/users/2",`{"disabled":false,"quotaBytes":0,"backendId":"local"}`,admin),200)
 requireCode(t,invoke(h,"GET","/api/auth/me","",c),401)
 s=httptest.NewRecorder();if e=a.createSession(s,httptest.NewRequest("GET","/",nil),u);e!=nil{t.Fatal(e)};c=s.Result().Cookies()[0]
 w=invoke(h,"POST","/api/user/api-token/regenerate",`{"scope":"upload"}`,c);requireCode(t,w,200);_ = json.Unmarshal(w.Body.Bytes(),&token)
 requireCode(t,invoke(h,"PATCH","/api/auth/password",`{"currentPassword":"test-password","newPassword":"new-password"}`,c),200)
 requireCode(t,invoke(h,"GET","/api/auth/me","",c),401);if a.token(token.APIUploadToken,true)!=nil{t.Fatal("password change did not revoke token")}
}
func TestTrustedProxy(t *testing.T){
 t.Setenv("TRUSTED_PROXY_CIDRS","10.0.0.0/24,192.0.2.5")
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 r:=httptest.NewRequest("GET","http://site.example/",nil);r.RemoteAddr="203.0.113.4:1234";r.Header.Set("X-Forwarded-For","1.2.3.4, 198.51.100.3, 192.0.2.5");r.Header.Set("X-Forwarded-Host","spoof.example")
 if a.ip(r)!="203.0.113.4"||a.requestHost(r)!="site.example"{t.Fatal("untrusted proxy accepted")}
 r.RemoteAddr="10.0.0.8:1234";if a.ip(r)!="198.51.100.3"{t.Fatal("wrong forwarded client")}
 if _,e=parseTrustedProxies("0.0.0.0/0");e==nil{t.Fatal("unsafe all-network trust accepted")}
}
func TestStorageHealth(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 b,e:=a.backend("local");if e!=nil{t.Fatal(e)}
 if h:=a.probeStorage(context.Background(),b);h["ok"]!=true{t.Fatalf("local probe failed: %v",h)}
 if h:=a.health("local");h["status"]!="healthy"{t.Fatalf("health missing: %v",h)}
 c:=a.capacity(b,0);if c["diskTotalBytes"]==nil||c["diskFreeBytes"]==nil{t.Fatal("filesystem capacity missing")}
 b.Quota.Valid=true;b.Quota.Int64=1000
 for _,tc:=range []struct{used int64;warning string}{{799,"normal"},{800,"warning"},{900,"critical"},{1000,"full"}}{
  if c=a.capacity(b,tc.used);c["warning"]!=tc.warning{t.Fatalf("capacity threshold: %v",c)}
 }
}
