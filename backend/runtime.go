package main
import (
 "net/http"
 "runtime"
 "time"
)
var startedAt=time.Now()
func(a *app) runtimeAPI(w http.ResponseWriter,r *http.Request){
 if a.require(w,r,false,false,true)==nil{return}
 var m runtime.MemStats;runtime.ReadMemStats(&m)
 jsonOut(w,200,M{"version":version,"goVersion":runtime.Version(),"os":runtime.GOOS,"arch":runtime.GOARCH,"heapBytes":m.HeapAlloc,"goroutines":runtime.NumGoroutine(),"uptimeSeconds":int64(time.Since(startedAt).Seconds()),"database":"SQLite"})
}
