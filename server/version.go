package main
import (
 "context"
 "errors"
 "fmt"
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
type githubRelease struct {
 Tag string `json:"tag_name"`
 Draft bool `json:"draft"`
 Prerelease bool `json:"prerelease"`
}

func chooseRelease(releases []githubRelease,current string) string {
 c:=releaseVersion.FindStringSubmatch(current)
 if c==nil{return ""}
 preview:=c[4]!=""
 best:=""
 for _,r:=range releases{
  m:=releaseVersion.FindStringSubmatch(r.Tag)
  if r.Draft||m==nil||r.Prerelease!=(m[4]!=""){continue}
  if r.Prerelease{
   if !preview{continue}
   // Preview builds follow the supported Beta/RC channels; ignore alpha and arbitrary tags.
   if !regexp.MustCompile("^(beta|rc)\\.[1-9][0-9]*$").MatchString(m[4]){continue}
  }
  if best==""||newerVersion(r.Tag,best){best=strings.TrimPrefix(r.Tag,"v")}
 }
 return best
}

func queryRelease(ctx context.Context,client *http.Client,endpoint,current string)(string,error){
 req,e:=http.NewRequestWithContext(ctx,http.MethodGet,endpoint,nil);if e!=nil{return "",e}
 req.Header.Set("Accept","application/vnd.github+json")
 req.Header.Set("X-GitHub-Api-Version","2022-11-28")
 res,e:=client.Do(req);if e!=nil{return "",e};defer res.Body.Close()
 if res.StatusCode!=http.StatusOK{return "",fmt.Errorf("release service HTTP %d",res.StatusCode)}
 var releases []githubRelease
 if e=json.NewDecoder(io.LimitReader(res.Body,4<<20)).Decode(&releases);e!=nil{return "",e}
 tag:=chooseRelease(releases,current)
 if tag==""{return "",errors.New("no eligible published release")}
 return tag,nil
}

var releaseCache struct{sync.Mutex;checked time.Time;tag string;failed bool}
func(a *app) versionAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 releaseCache.Lock();defer releaseCache.Unlock()
 age:=time.Since(releaseCache.checked)
 // Rate-limit explicit refreshes and failed lookups, including concurrent callers.
 if age>time.Hour || (releaseCache.failed||r.URL.Query().Get("refresh")=="1")&&age>time.Minute{
  client:=&http.Client{Timeout:5*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
  tag,e:=queryRelease(r.Context(),client,"https://api.github.com/repos/O96u/PicHost/releases?per_page=100",version)
  releaseCache.checked=time.Now()
  releaseCache.failed=e!=nil
  if e==nil{releaseCache.tag=tag}
 }
 var latest,link any
 if releaseCache.tag!=""&&!releaseCache.failed{latest=releaseCache.tag;link="https://github.com/O96u/PicHost/releases/tag/v"+releaseCache.tag}
 jsonOut(w,200,M{"currentVersion":version,"latestVersion":latest,"updateAvailable":latest!=nil&&newerVersion(releaseCache.tag,version),"releaseUrl":link,"checkFailed":releaseCache.failed})
}
