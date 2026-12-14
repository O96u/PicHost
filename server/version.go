package main
import (
 "encoding/json"
 "io"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "sync"
 "time"
)
var releaseVersion=regexp.MustCompile("^v?([0-9]+)\\.([0-9]+)\\.([0-9]+)(?:-([a-zA-Z0-9.-]+))?$")
func newerVersion(candidate,current string)bool{
 a,b:=releaseVersion.FindStringSubmatch(candidate),releaseVersion.FindStringSubmatch(current);if a==nil||b==nil{return false}
 for i:=1;i<=3;i++{x,e:=strconv.ParseUint(a[i],10,32);y,f:=strconv.ParseUint(b[i],10,32);if e!=nil||f!=nil{return false};if x!=y{return x>y}}
 if a[4]==b[4]{return false};if a[4]==""{return true};if b[4]==""{return false}
 x,y:=strings.Split(a[4],"."),strings.Split(b[4],".");for i:=0;i<len(x)&&i<len(y);i++{if x[i]==y[i]{continue};xn,xe:=strconv.ParseUint(x[i],10,64);yn,ye:=strconv.ParseUint(y[i],10,64);if xe==nil&&ye==nil{return xn>yn};if xe==nil{return false};if ye==nil{return true};return x[i]>y[i]};return len(x)>len(y)
}
var releaseCache struct{sync.Mutex;checked time.Time;tag string}
func(a *app) versionAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 releaseCache.Lock();defer releaseCache.Unlock()
 if time.Since(releaseCache.checked)>time.Hour{
  releaseCache.checked=time.Now();req,e:=http.NewRequestWithContext(r.Context(),"GET","https://api.github.com/repos/O96u/PicHost/releases/latest",nil)
  if e==nil{req.Header.Set("Accept","application/vnd.github+json");client:=&http.Client{Timeout:5*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}};res,e:=client.Do(req);if e==nil{defer res.Body.Close();var data struct{Tag string `json:"tag_name"`;Draft,Prerelease bool};if res.StatusCode==200&&json.NewDecoder(io.LimitReader(res.Body,1<<20)).Decode(&data)==nil&&!data.Draft&&!data.Prerelease&&releaseVersion.MatchString(data.Tag){releaseCache.tag=strings.TrimPrefix(data.Tag,"v")}}}
 }
 var latest,link any;if releaseCache.tag!=""{latest=releaseCache.tag;link="https://github.com/O96u/PicHost/releases/tag/v"+releaseCache.tag}
 jsonOut(w,200,M{"currentVersion":version,"latestVersion":latest,"updateAvailable":newerVersion(releaseCache.tag,version),"releaseUrl":link})
}
