package main

import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
)

func TestReleaseSelection(t *testing.T){
 releases:=[]githubRelease{
  {Tag:"v2.0.0-beta.5",Prerelease:true},
  {Tag:"v2.0.0-beta.10",Prerelease:true},
  {Tag:"v2.0.0-rc.1",Prerelease:true},
  {Tag:"v2.1.0-beta.1",Prerelease:true,Draft:true},
  {Tag:"v2.2.0-alpha.1",Prerelease:true},
  {Tag:"v1.4.5"},
  {Tag:"v99.0.0",Prerelease:true},
  {Tag:"invalid"},
 }
 for _,tc:=range []struct{current,want string}{{"2.0.0-beta.5","2.0.0-rc.1"},{"2.0.0","1.4.5"}}{
  if got:=chooseRelease(releases,tc.current);got!=tc.want{t.Fatalf("%s: got %s want %s",tc.current,got,tc.want)}
 }
 releases=append(releases,githubRelease{Tag:"v2.0.0"})
 if got:=chooseRelease(releases,"2.0.0-rc.1");got!="2.0.0"{t.Fatal(got)}
 if !newerVersion("2.0.0-beta.10","2.0.0-beta.9"){t.Fatal("numeric beta ordering")}
 if newerVersion("1.4.5","2.0.0-beta.5"){t.Fatal("older stable release is not an update")}
}

func TestQueryRelease(t *testing.T){
 for _,tc:=range []struct{status int;body,want string;fail bool}{
  {200,`[{"tag_name":"v2.0.0-beta.6","prerelease":true}]`,"2.0.0-beta.6",false},
  {200,`[{"tag_name":"v2.0.0-beta.6","prerelease":true,"draft":true}]`,"",true},
  {429,`{}`,"",true},
  {200,`not json`,"",true},
 }{
  srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(tc.status);_,_=w.Write([]byte(tc.body))}))
  got,e:=queryRelease(context.Background(),srv.Client(),srv.URL,"2.0.0-beta.5")
  srv.Close()
  if (e!=nil)!=tc.fail||got!=tc.want{t.Fatalf("%+v: got %q err %v",tc,got,e)}
 }
}
