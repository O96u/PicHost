package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/color"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

// Use the real HTTP handler, separate ordinary accounts and genuine uploaded
// files. Assertions cover both responses and persistent state.
func TestCrossUserDataIsolation(t *testing.T) {
	t.Setenv("SETUP_TOKEN", "")
	t.Setenv("SITE_BASE_URL", "")
	a, err := newApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.db.Close()
	h := a.handler()
	w := invoke(h, "POST", "/api/setup", `{"username":"admin","password":"test-password"}`, nil)
	requireCode(t, w, 200)
	admin := w.Result().Cookies()[0]

	type account struct {
		id int64
		cookie *http.Cookie
	}
	newAccount := func(name string) account {
		t.Helper()
		requireCode(t, invoke(h, "POST", "/api/admin/users", fmt.Sprintf(`{"username":%q,"password":"test-password","role":"user"}`, name), admin), 200)
		var id int64
		if err := a.db.QueryRow("SELECT id FROM users WHERE username=?", name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		session := httptest.NewRecorder()
		if err := a.createSession(session, httptest.NewRequest("GET", "/", nil), &user{ID:id, Username:name, Role:"user"}); err != nil {
			t.Fatal(err)
		}
		return account{id, session.Result().Cookies()[0]}
	}
	alice, bob := newAccount("alice"), newAccount("bob")
	body := func(v any) string {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	request := func(method, path string, payload any, c *http.Cookie, rawToken string) *httptest.ResponseRecorder {
		t.Helper()
		raw := ""
		if payload != nil {
			raw = body(payload)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		if raw != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if c != nil {
			req.AddCookie(c)
		}
		if rawToken != "" {
			req.Header.Set("Auth-Token", rawToken)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	multipartRequest := func(path, field, name string, data []byte, c *http.Cookie, rawToken string) *httptest.ResponseRecorder {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile(field, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err = mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		if c != nil {
			req.AddCookie(c)
		}
		if rawToken != "" {
			req.Header.Set("Auth-Token", rawToken)
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	png := fixturePNG(t, color.White)
	replacement := fixturePNG(t, color.Black)
	upload := func(c *http.Cookie, name string) string {
		t.Helper()
		res := multipartRequest("/api/images/upload", "files", name, png, c, "")
		requireCode(t, res, 200)
		var result struct{ Items []struct{ Key string } }
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || len(result.Items) != 1 || result.Items[0].Key == "" {
			t.Fatalf("invalid upload: %s", res.Body.String())
		}
		return result.Items[0].Key
	}
	ak, bk := upload(alice.cookie, "alice.png"), upload(bob.cookie, "bob.png")
	if ak == bk {
		t.Fatal("cross-user deduplication returned another user's key")
	}
	createTag := func(c *http.Cookie, name string) int64 {
		t.Helper()
		res := request("POST", "/api/tags", M{"name":name}, c, "")
		requireCode(t, res, 200)
		var result struct{ Tag struct{ ID int64 } }
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || result.Tag.ID <= 0 {
			t.Fatalf("invalid tag: %s", res.Body.String())
		}
		return result.Tag.ID
	}
	at, bt := createTag(alice.cookie, "alice-private"), createTag(bob.cookie, "bob-private")
	extra := createTag(alice.cookie, "alice-extra")
	for _, tc := range []struct{ c *http.Cookie; key string; tag int64 }{{alice.cookie,ak,at},{bob.cookie,bk,bt}} {
		requireCode(t, request("POST", "/api/images/tags", M{"key":tc.key,"tagIds":[]int64{tc.tag}}, tc.c, ""), 200)
	}
	requireCode(t, request("PATCH", "/api/images/details", M{"key":bk,"displayName":"Bob original"}, bob.cookie, ""), 200)
	original, err := os.ReadFile(a.imagePath(bk))
	if err != nil {
		t.Fatal(err)
	}
	assertBob := func() {
		t.Helper()
		got, err := os.ReadFile(a.imagePath(bk))
		if err != nil || !bytes.Equal(got, original) {
			t.Fatal("foreign file modified or removed")
		}
		var owner int64
		var name, display, hash string
		if err := a.db.QueryRow("SELECT i.user_id,i.original_name,d.display_name,d.sha256 FROM images i JOIN image_details d ON d.image_key=i.key WHERE i.key=?", bk).Scan(&owner,&name,&display,&hash); err != nil || owner != bob.id || name != "bob.png" || display != "Bob original" || hash != hashBytes(original) {
			t.Fatalf("foreign image metadata changed: %d %q %q %q %v",owner,name,display,hash,err)
		}
		var count int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM image_tags WHERE image_key=? AND tag_id=?",bk,bt).Scan(&count); err != nil || count != 1 {
			t.Fatal("foreign tag association modified")
		}
		if err := a.db.QueryRow("SELECT COUNT(*) FROM image_tags WHERE image_key=?",bk).Scan(&count); err != nil || count != 1 {
			t.Fatal("foreign tag associations changed")
		}
		if err := a.db.QueryRow("SELECT name FROM tags WHERE id=? AND user_id=?",bt,bob.id).Scan(&name); err != nil || name != "bob-private" {
			t.Fatal("foreign tag modified")
		}
	}
	assertTrash := func(key string, want int) {
		t.Helper()
		var count int
		if err := a.db.QueryRow("SELECT COUNT(*) FROM image_trash WHERE image_key=?",key).Scan(&count); err != nil || count != want {
			t.Fatalf("trash state %s: got %d want %d: %v",key,count,want,err)
		}
	}
	assertList := func(path string, c *http.Cookie, rawToken string, total int, absent string) {
		t.Helper()
		res := request("GET",path,nil,c,rawToken)
		requireCode(t,res,200)
		var result struct{Total int; Items []struct{Key string}}
		if err := json.Unmarshal(res.Body.Bytes(),&result); err != nil || result.Total != total {
			t.Fatalf("wrong list for %s: %s",path,res.Body.String())
		}
		for _, item := range result.Items {
			if absent != "" && item.Key == absent {
				t.Fatal("foreign image exposed")
			}
		}
	}
	assertMixed := func(res *httptest.ResponseRecorder, field, own, foreign string) {
		t.Helper()
		requireCode(t,res,200)
		var result struct {
			Success bool
			Deleted, Restored []string
			Failed []struct{Key string; Error struct{Code string}}
		}
		if err := json.Unmarshal(res.Body.Bytes(),&result); err != nil {
			t.Fatal(err)
		}
		done := result.Deleted
		if field == "restored" {
			done = result.Restored
		}
		if result.Success || len(done)!=1 || done[0]!=own || len(result.Failed)!=1 || result.Failed[0].Key!=foreign || result.Failed[0].Error.Code!="FORBIDDEN" {
			t.Fatalf("incorrect mixed batch result: %s",res.Body.String())
		}
	}

	t.Run("gallery_search_count_stats_logs",func(t *testing.T){
		assertList("/api/images",alice.cookie,"",1,bk)
		assertList("/api/images?userId="+fmt.Sprint(bob.id),alice.cookie,"",1,bk)
		assertList("/api/images/search?q="+url.QueryEscape("Bob original"),alice.cookie,"",0,bk)
		assertList("/api/images/count?q=bob",alice.cookie,"",0,bk)
		assertList("/api/images?tagIds="+fmt.Sprint(bt),alice.cookie,"",0,bk)
		assertList("/api/images",admin,"",2,"")
		res := request("GET","/api/stats",nil,alice.cookie,"")
		requireCode(t,res,200)
		var stats struct{StoredCount int}
		if err:=json.Unmarshal(res.Body.Bytes(),&stats);err!=nil||stats.StoredCount!=1{
			t.Fatalf("foreign stats exposed: %s",res.Body.String())
		}
		res=request("GET","/api/logs?userId="+fmt.Sprint(bob.id),nil,alice.cookie,"")
		requireCode(t,res,200)
		var logs struct{Total int;Items []struct{UserID int64}}
		if err:=json.Unmarshal(res.Body.Bytes(),&logs);err!=nil||logs.Total<1||len(logs.Items)==0{
			t.Fatalf("missing own logs: %s",res.Body.String())
		}
		for _,item:=range logs.Items{if item.UserID!=alice.id{t.Fatal("foreign log exposed")}}
	})

	t.Run("foreign_metadata_replacement_and_tags",func(t *testing.T){
		requireCode(t,request("PATCH","/api/images/details",M{"key":bk,"displayName":"unauthorized"},alice.cookie,""),403)
		requireCode(t,multipartRequest("/api/images/replace?key="+url.QueryEscape(bk),"file","changed.png",replacement,alice.cookie,""),403)
		requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(bk),nil,alice.cookie,""),403)
		requireCode(t,request("PATCH","/api/tags/"+fmt.Sprint(bt),M{"name":"unauthorized"},alice.cookie,""),404)
		requireCode(t,request("DELETE","/api/tags/"+fmt.Sprint(bt),nil,alice.cookie,""),404)
		requireCode(t,request("POST","/api/tags/merge",M{"targetId":at,"sourceIds":[]int64{extra,bt}},alice.cookie,""),400)
		var count int
		if err:=a.db.QueryRow("SELECT COUNT(*) FROM tags WHERE id=?",extra).Scan(&count);err!=nil||count!=1{t.Fatal("failed merge did not roll back")}
		requireCode(t,request("POST","/api/tags/merge",M{"targetId":bt,"sourceIds":[]int64{at}},alice.cookie,""),400)
		for _, method:=range []string{"POST","PATCH"}{
			requireCode(t,request(method,"/api/images/tags",M{"key":bk,"tagIds":[]int64{at}},alice.cookie,""),403)
			requireCode(t,request(method,"/api/images/tags",M{"key":ak,"tagIds":[]int64{bt}},alice.cookie,""),403)
		}
		requireCode(t,request("DELETE","/api/images/tags?key="+url.QueryEscape(bk)+"&tagId="+fmt.Sprint(at),nil,alice.cookie,""),403)
		for _,action:=range []string{"add","remove"}{
			requireCode(t,request("POST","/api/images/batch-tags",M{"keys":[]string{ak,bk},"tagIds":[]int64{at},"action":action},alice.cookie,""),403)
			if err:=a.db.QueryRow("SELECT COUNT(*) FROM image_tags WHERE image_key=? AND tag_id=?",ak,at).Scan(&count);err!=nil||count!=1{t.Fatal("mixed tag batch changed own association before rollback")}
		}
		requireCode(t,request("POST","/api/images/batch-tags",M{"keys":[]string{ak,bk},"tagIds":[]int64{extra},"action":"add"},alice.cookie,""),403)
		if err:=a.db.QueryRow("SELECT COUNT(*) FROM image_tags WHERE image_key=? AND tag_id=?",ak,extra).Scan(&count);err!=nil||count!=0{t.Fatal("mixed tag batch partially committed")}
		assertBob()
		assertTrash(bk,0)
	})

	t.Run("token_data_isolation",func(t *testing.T){
		generate:=func(c *http.Cookie,scope string)string{
			t.Helper()
			res:=request("POST","/api/user/api-token/regenerate",M{"scope":scope},c,"")
			requireCode(t,res,200)
			var token struct{APIUploadToken string}
			if err:=json.Unmarshal(res.Body.Bytes(),&token);err!=nil||token.APIUploadToken==""{t.Fatal("token missing")}
			return token.APIUploadToken
		}
		for _,scope:=range []string{"upload","manage"}{
			for _,c:=range []*http.Cookie{alice.cookie,admin}{
				raw:=generate(c,scope)
				want:=403
				if scope=="upload"{want=401}
				requireCode(t,request("PATCH","/api/images/details",M{"key":bk,"displayName":"unauthorized"},nil,raw),want)
				requireCode(t,multipartRequest("/api/images/replace?key="+url.QueryEscape(bk),"file","changed.png",replacement,nil,raw),want)
				requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(bk),nil,nil,raw),want)
				requireCode(t,request("POST","/api/images/tags",M{"key":bk,"tagIds":[]int64{bt}},nil,raw),401)
				if scope=="manage"{
					total:=1
					if c==admin{total=0}
					assertList("/api/images",nil,raw,total,bk)
				}else{requireCode(t,request("GET","/api/images",nil,nil,raw),401)}
			}
		}
		assertBob()
		assertTrash(bk,0)
	})

	t.Run("mixed_delete_restore_purge",func(t *testing.T){
		keys:=M{"keys":[]string{ak,bk}}
		assertMixed(request("POST","/api/images/batch-delete",keys,alice.cookie,""),"deleted",ak,bk)
		assertTrash(ak,1)
		assertTrash(bk,0)
		assertBob()
		requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(bk),nil,bob.cookie,""),200)
		assertTrash(bk,1)
		assertList("/api/images/trash",alice.cookie,"",1,bk)
		assertList("/api/images/trash",admin,"",2,"")
		requireCode(t,request("POST","/api/images/trash/restore",M{"key":bk},alice.cookie,""),403)
		requireCode(t,request("DELETE","/api/images/trash",M{"key":bk},alice.cookie,""),403)
		assertMixed(request("POST","/api/images/trash/restore",keys,alice.cookie,""),"restored",ak,bk)
		assertTrash(ak,0)
		assertTrash(bk,1)
		requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(ak),nil,alice.cookie,""),200)
		assertMixed(request("DELETE","/api/images/trash",keys,alice.cookie,""),"deleted",ak,bk)
		if _,err:=os.Stat(a.imagePath(ak));!os.IsNotExist(err){t.Fatalf("own purge did not remove file: %v",err)}
		assertTrash(bk,1)
		assertBob()
		requireCode(t,request("POST","/api/images/trash/restore",M{"key":bk},admin,""),200)
		assertTrash(bk,0)
	})

	t.Run("direct_delete_without_trash_and_admin_control",func(t *testing.T){
		requireCode(t,request("PATCH","/api/settings",M{"trashEnabled":false},admin,""),200)
		requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(bk),nil,alice.cookie,""),403)
		assertBob()
		assertTrash(bk,0)
		// An authorized replacement is not rejected by the new 403 mapping.
		requireCode(t,multipartRequest("/api/images/replace?key="+url.QueryEscape(bk),"file","changed.png",replacement,admin,""),200)
		got,err:=os.ReadFile(a.imagePath(bk))
		if err!=nil||!bytes.Equal(got,replacement){t.Fatal("administrator replacement failed")}
		var owner int64
		if err:=a.db.QueryRow("SELECT user_id FROM images WHERE key=?",bk).Scan(&owner);err!=nil||owner!=bob.id{t.Fatal("replacement changed image owner")}
		requireCode(t,request("DELETE","/api/logs",nil,alice.cookie,""),200)
		var count int
		if err:=a.db.QueryRow("SELECT COUNT(*) FROM activity_logs WHERE user_id=?",bob.id).Scan(&count);err!=nil||count==0{t.Fatal("ordinary log clear removed foreign logs")}
		if err:=a.db.QueryRow("SELECT COUNT(*) FROM activity_logs WHERE user_id=?",alice.id).Scan(&count);err!=nil||count!=0{t.Fatal("own logs not cleared")}
		requireCode(t,request("DELETE","/api/images?key="+url.QueryEscape(bk),nil,admin,""),200)
		if _,err:=os.Stat(a.imagePath(bk));!os.IsNotExist(err){t.Fatalf("authorized direct delete failed: %v",err)}
	})
}
