package main

import (
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "encoding/base64"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "time"
 "bytes"
)
const settingSQL="INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value"
func loadSecretKey(dir string)([]byte,error){
 path:=filepath.Join(dir,"secret.key")
 data,e:=os.ReadFile(path);if e==nil{if len(data)!=32{return nil,errors.New("Invalid encryption key")};return data,nil}
 if !os.IsNotExist(e){return nil,e}
 // Never silently regenerate a key for an existing encrypted database.
 data=make([]byte,32);if _,e=rand.Read(data);e!=nil{return nil,e}
 tmp,e:=os.CreateTemp(dir,"key-");if e!=nil{return nil,e};defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return nil,e};if e=tmp.Sync();e!=nil{tmp.Close();return nil,e};if e=tmp.Close();e!=nil{return nil,e}
 if e=os.Link(tmp.Name(),path);e!=nil{if os.IsExist(e){return loadSecretKey(dir)};return nil,e};return data,nil
}
func(a *app) aead()(cipher.AEAD,error){b,e:=aes.NewCipher(a.secretKey);if e!=nil{return nil,e};return cipher.NewGCM(b)}
func(a *app) seal(label,value string)(string,error){
 g,e:=a.aead();if e!=nil{return "",e};nonce:=make([]byte,g.NonceSize());if _,e=rand.Read(nonce);e!=nil{return "",e}
 return "enc:v1:"+base64.RawStdEncoding.EncodeToString(g.Seal(nonce,nonce,[]byte(value),[]byte(label))),nil
}
func(a *app) unseal(label,value string)(string,error){
 if !strings.HasPrefix(value,"enc:v1:"){return "",errors.New("Unencrypted secret rejected")}
 g,e:=a.aead();if e!=nil{return "",e};raw,e:=base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value,"enc:v1:"));if e!=nil||len(raw)<g.NonceSize(){return "",errors.New("Invalid encrypted secret")}
 out,e:=g.Open(nil,raw[:g.NonceSize()],raw[g.NonceSize():],[]byte(label));return string(out),e
}
func(a *app) migrateSecrets()error{
 rows,e:=a.db.Query("SELECT id,secret FROM storage_backends");if e!=nil{return e}
 type entry struct{id,value string};all:=[]entry{}
 for rows.Next(){var x entry;if e=rows.Scan(&x.id,&x.value);e!=nil{rows.Close();return e};all=append(all,x)}
 e=rows.Err();rows.Close();if e!=nil{return e}
 tx,e:=a.db.Begin();if e!=nil{return e};defer tx.Rollback()
 for _,x:=range all{
  if strings.HasPrefix(x.value,"enc:v1:"){if _,e=a.unseal("storage:"+x.id,x.value);e!=nil{return e};continue}
  var check backendSecrets;if e=json.Unmarshal([]byte(x.value),&check);e!=nil{return e}
  encrypted,e:=a.seal("storage:"+x.id,x.value);if e!=nil{return e}
  if _,e=tx.Exec("UPDATE storage_backends SET secret=? WHERE id=?",encrypted,x.id);e!=nil{return e}
 };if e=tx.Commit();e!=nil{return e};for _,k:=range []string{"turnstileSecretKey","capSecret","cdnPurgeConfig"}{if v:=a.setting(k,"");v!=""{if _,e=a.unseal("setting:"+k,v);e!=nil{return e}}};return nil
}
func(a *app) authWork(w http.ResponseWriter)bool{select{case a.authSlots<-struct{}{}:return true;default:fail(w,429,"RATE_LIMIT","Authentication busy");return false}}
func originURL(raw string)(*url.URL,error){
 u,e:=url.Parse(raw);if e!=nil||!validHTTP(raw)||u.ForceQuery||!validHostname(u.Hostname())||u.Path!=""&&u.Path!="/"{return nil,errors.New("Expected HTTP(S) origin without path")};return u,nil
}
func equalOrigin(left,right string)bool{
 a,e:=originURL(left);b,e2:=originURL(right);if e!=nil||e2!=nil{return false}
 port:=func(u *url.URL)string{if p:=u.Port();p!=""{return p};if u.Scheme=="https"{return "443"};return "80"}
 return a.Scheme==b.Scheme&&strings.EqualFold(a.Hostname(),b.Hostname())&&port(a)==port(b)
}
func validateDomains(site,img string,separation bool)error{
 var s,i *url.URL;var e error
 if site!=""{s,e=originURL(site);if e!=nil{return e}}
 if img!=""{i,e=originURL(img);if e!=nil{return e}}
 if separation&&(s==nil||i==nil||strings.EqualFold(s.Hostname(),i.Hostname())){return errors.New("Two distinct hostnames are required for domain separation")}
 return nil
}
func(a *app) requestHost(r *http.Request)string{
 if a.trustsPeer(r){if v:=strings.TrimSpace(r.Header.Get("X-Forwarded-Host"));v!=""&&!strings.ContainsAny(v,",/\\?# \r\n"){if _,e:=originURL("http://"+v);e==nil{return v}}}
 return r.Host
}
func hostname(raw string)string{u,e:=url.Parse(raw);if e!=nil{return ""};return strings.ToLower(u.Hostname())}
func(a *app) imageOrigin(r *http.Request)string{if s:=a.setting("imageBaseUrl","");s!=""{return s};return a.origin(r)}
func imageRequest(r *http.Request)bool{if r.URL.Path==cdnProbePath{return r.Method=="GET"||r.Method=="HEAD"};p:=strings.TrimPrefix(r.URL.Path,"/");p=strings.TrimPrefix(p,"thumb/");return (r.Method=="GET"||r.Method=="HEAD")&&imageKey.MatchString(p)}
func(a *app) hostAllowed(w http.ResponseWriter,r *http.Request,random ...bool)bool{
 if a.setting("domainSeparation","false")!="true"{return true}
 // Permit direct loopback container probes, not forwarded or public health requests.
 if r.Method=="GET"&&r.URL.Path=="/api/health"&&r.Header.Get("X-Forwarded-Host")==""&&r.Header.Get("X-Forwarded-For")==""{h,_,e:=net.SplitHostPort(r.RemoteAddr);if e==nil&&net.ParseIP(h).IsLoopback(){host:=hostname("http://"+r.Host);if host=="localhost"||host=="127.0.0.1"||host=="::1"{return true}}}
 s:=hostname(a.setting("siteBaseUrl",""));i:=hostname(a.setting("imageBaseUrl",""));h:=hostname("http://"+a.requestHost(r))
 isImage:=imageRequest(r);if len(random)>0{isImage=isImage||random[0]}else{isImage=isImage||a.randomRequest(r)}
 if s!=""&&i!=""&&((h==s&&!isImage)||((h==i||a.cdnHost(h))&&isImage)){return true}
 fail(w,404,"NOT_FOUND","Not available on this host");return false
}
func(a *app) allowImage(w http.ResponseWriter,r *http.Request)bool{
 raw:=a.setting("allowedRefererHosts","");if raw==""{return true}
 // Missing Referer is intentionally allowed for direct links. This is not authentication.
 w.Header().Add("Vary","Referer");w.Header().Set("Cache-Control","private, no-store");w.Header().Set("Cloudflare-CDN-Cache-Control","no-store")
 ref:=r.Header.Get("Referer");if ref==""{return true};h:=hostname(ref)
 if h!=""&&(h==hostname(a.origin(r))||h==hostname(a.imageOrigin(r))){return true}
 for _,v:=range strings.Split(raw,","){if h!=""&&h==v{return true}}
 fail(w,403,"FORBIDDEN","Referer not allowed");return false
}
func imageCache(w http.ResponseWriter){if w.Header().Get("Cloudflare-CDN-Cache-Control")=="no-store"{w.Header().Set("Cache-Control","private, no-store")}else{w.Header().Set("Cache-Control","public, max-age=0, must-revalidate")}}
func(a *app) verificationPublic()M{return M{"method":a.setting("loginVerificationMethod","slider"),"turnstileSiteKey":a.setting("turnstileSiteKey",""),"capApiEndpoint":a.setting("capApiEndpoint","")}}
func(a *app) secretSetting(k string)string{v:=a.setting(k,"");if v==""{return ""};p,e:=a.unseal("setting:"+k,v);if e!=nil{return ""};return p}
var verifyHTTP=&http.Client{Timeout:5*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
func(a *app) verifyLogin(r *http.Request,b authBody)bool{
 method:=a.setting("loginVerificationMethod","slider");if method=="none"{return true};if method=="slider"{return a.checkCaptcha(b.CaptchaID,b.CaptchaPosition,true)}
 var target,kind,token,secret string;var body io.Reader
 switch method{
 case "turnstile":
  target="https://challenges.cloudflare.com/turnstile/v0/siteverify";kind="application/x-www-form-urlencoded";token=b.TurnstileToken;secret=a.secretSetting("turnstileSecretKey")
  body=strings.NewReader(url.Values{"secret":{secret},"response":{token},"remoteip":{a.ip(r)}}.Encode())
 case "cap":
  target=strings.TrimRight(a.setting("capApiEndpoint",""),"/")+"/siteverify";kind="application/json";token=b.CapToken;secret=a.secretSetting("capSecret")
  raw,_:=json.Marshal(M{"secret":secret,"response":token});body=bytes.NewReader(raw)
 default:return false
 }
 if token==""||len(token)>8192||secret==""{return false}
 req,e:=http.NewRequestWithContext(r.Context(),"POST",target,body);if e!=nil{return false};req.Header.Set("Content-Type",kind)
 resp,e:=verifyHTTP.Do(req);if e!=nil{return false};defer resp.Body.Close()
 var result struct{Success bool;Hostname string}
 if resp.StatusCode!=200||json.NewDecoder(io.LimitReader(resp.Body,64<<10)).Decode(&result)!=nil||!result.Success{return false}
 if method=="turnstile"&&result.Hostname!=""&&!strings.EqualFold(result.Hostname,hostname(a.origin(r))){return false};return true
}
