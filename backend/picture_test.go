package main
import (
 "bytes"
 "context"
 "encoding/binary"
 "image"
 "image/color"
 "image/jpeg"
 "image/png"
 "os"
 "sync"
 "testing"
)
func fixturePNG(t *testing.T, c color.Color)[]byte{t.Helper();img:=image.NewRGBA(image.Rect(0,0,12,8));img.Set(0,0,c);var b bytes.Buffer;if e:=png.Encode(&b,img);e!=nil{t.Fatal(e)};return b.Bytes()}
func TestImageLifecycle(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if _,e=a.db.Exec("INSERT INTO users(username,password_hash,role) VALUES('admin','test','admin'),('other','test','user')");e!=nil{t.Fatal(e)}
 raw:=fixturePNG(t,color.White);u:=&user{ID:1,Username:"admin",Role:"admin"};other:=&user{ID:2,Username:"other",Role:"user"}
 var wg sync.WaitGroup;keys:=make(chan string,4);errs:=make(chan error,4)
 for range 4{wg.Add(1);go func(){defer wg.Done();f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{errs<-e;return};defer os.Remove(f.path);i,_,e:=a.storeImage(context.Background(),f,u,"web",nil);if e!=nil{errs<-e;return};keys<-i.Key}()}
 wg.Wait();close(keys);close(errs);for e:=range errs{t.Fatal(e)};key:="";for k:=range keys{if key!=""&&key!=k{t.Fatal("concurrent duplicate")};key=k};if key==""{t.Fatal("no image")}
 f,e:=a.stage(bytes.NewReader(raw),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 i,_,e:=a.storeImage(context.Background(),f,other,"web",nil);if e!=nil||i.Key==key{t.Fatal("cross-user dedup")}
 if n,_:=a.removeImage(other,key);n!=403{t.Fatal("unauthorized deletion")}
 if n,_:=a.removeImage(u,key);n!=200{t.Fatal("soft delete failed")}
 if _,e=os.Stat(a.imagePath(key));e!=nil{t.Fatal("soft delete removed file")}
 a.storageMu.Lock();n,_:=a.trashOne(u,key,false);a.storageMu.Unlock();if n!=200{t.Fatal("restore failed")}
 next:=fixturePNG(t,color.Black);f,e=a.stage(bytes.NewReader(next),"replacement.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 if e=a.replaceLocal(context.Background(),u,key,f);e!=nil{t.Fatal(e)}
 got,e:=os.ReadFile(a.imagePath(key));if e!=nil||!bytes.Equal(got,next){t.Fatal("replacement failed")}
 var hash string;if e=a.db.QueryRow("SELECT sha256 FROM image_details WHERE image_key=?",key).Scan(&hash);e!=nil||hash!=hashBytes(next){t.Fatal("replacement index stale")}
}
func TestSafeSVGAndICO(t *testing.T){
 safe:=[]byte("<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"24\" height=\"24\"><path d=\"M1 1 L2 2\" fill=\"#fff\"/></svg>")
 mime,w,h,e:=validatePicture(safe);if e!=nil||mime!="image/svg+xml"||w!=24||h!=24{t.Fatalf("safe SVG rejected: %v",e)}
 for _,raw:=range []string{"<svg><script>alert(1)</script></svg>","<svg><path onclick=\"alert(1)\"/></svg>","<!DOCTYPE svg><svg/>","<svg><path fill=\"url(https://x)\"/></svg>","<svg><image href=\"https://x\"/></svg>","<svg xmlns=\"http://www.w3.org/2000/svg\"><foreignObject/></svg>"}{if _,_,_,e:=validatePicture([]byte(raw));e==nil{t.Fatalf("unsafe SVG accepted: %s",raw)}}
 p:=fixturePNG(t,color.White);ico:=make([]byte,22);ico[2]=1;ico[4]=1;ico[6]=12;ico[7]=8;binary.LittleEndian.PutUint32(ico[14:18],uint32(len(p)));binary.LittleEndian.PutUint32(ico[18:22],22);ico=append(ico,p...)
 if mime,w,h,e=validatePicture(ico);e!=nil||mime!="image/x-icon"||w!=12||h!=8{t.Fatalf("ICO rejected: %v",e)}
 binary.LittleEndian.PutUint32(ico[18:22],0xffffffff);if _,_,_,e=validatePicture(ico);e==nil{t.Fatal("invalid ICO offset accepted")}
}
func TestCompressionAndExif(t *testing.T){
 a,e:=newApp(t.TempDir());if e!=nil{t.Fatal(e)};defer a.db.Close()
 if e=a.applyConfig(M{"compressionMode":"webp","webpQuality":float64(80)});e!=nil{t.Fatal(e)}
 f,e:=a.stage(bytes.NewReader(fixturePNG(t,color.White)),"test.png");if e!=nil{t.Fatal(e)};defer os.Remove(f.path)
 out,e:=a.processUpload(f);if e!=nil{t.Fatal(e)};defer os.Remove(out.path);if out.mime!="image/webp"||out.width!=12||out.height!=8{t.Fatal("unexpected WebP result")}
 var b bytes.Buffer;if e=jpeg.Encode(&b,image.NewRGBA(image.Rect(0,0,4,4)),nil);e!=nil{t.Fatal(e)}
 j:=b.Bytes();segment:=[]byte{0xff,0xe1,0,8,'E','x','i','f',0,0};raw:=append(append(append([]byte{},j[:2]...),segment...),j[2:]...)
 clean,e:=stripExif(raw,"image/jpeg");if e!=nil||!bytes.Equal(clean,j){t.Fatal("EXIF segment not removed")}
}
