package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestStartupGateBlocksWritesAndPublishesReady(t *testing.T){
 g:=newStartupGate()
 for _,stage:=range []string{"detecting","snapshot","accounts","images","verifying","publishing","opening","failed"}{
  g.setStage(stage)
  w:=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("GET","/api/startup",nil))
  if w.Code!=200||!strings.Contains(w.Body.String(),`"stage":"`+stage+`"`){t.Fatalf("stage %s: %d %s",stage,w.Code,w.Body.String())}
  for _,p:=range []string{"/api/setup","/api/auth/login","/api/images/upload","/api/images/trash/restore"}{
   w:=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("POST",p,strings.NewReader("{}")))
   if w.Code!=503{t.Fatalf("startup allowed mutation: %s %d",p,w.Code)}
  }
  w=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("GET","/api/health",nil))
  if w.Code!=503{t.Fatal("startup advertised healthy")}
  w=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("GET","/",nil))
  if w.Code!=503||!strings.Contains(w.Body.String(),"PicHost")||w.Header().Get("Cache-Control")!="no-store"{t.Fatal("startup page unavailable")}
 }
 g.publish(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.URL.Path=="/api/startup"{jsonOut(w,200,M{"stage":"ready"});return};w.WriteHeader(204)}))
 w:=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("GET","/api/startup",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),`"stage":"ready"`){t.Fatal("ready status missing")}
 w=httptest.NewRecorder();g.ServeHTTP(w,httptest.NewRequest("POST","/api/setup",nil))
 if w.Code!=204{t.Fatal("ready handler not installed")}
}
