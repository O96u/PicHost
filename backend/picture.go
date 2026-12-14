package main

import (
 "bytes"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "encoding/xml"
 "errors"
 "image"
 "image/png"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "unicode"
 "sync"
 webpenc "github.com/gen2brain/webp"
)

var webpEncodeMu sync.Mutex
func hashBytes(data []byte)string{h:=sha256.Sum256(data);return hex.EncodeToString(h[:])}
func imageExtension(mime string)string{return map[string]string{"image/jpeg":"jpg","image/png":"png","image/gif":"gif","image/webp":"webp","image/svg+xml":"svg","image/x-icon":"ico"}[mime]}
func validDimensions(w,h int)bool{return w>0&&h>0&&int64(w)<=16_000_000/int64(h)}
func validatePicture(data []byte)(string,int,int,error){
 if len(data)>=4&&bytes.Equal(data[:4],[]byte{0,0,1,0}){
  img,e:=decodeICO(data);if e!=nil{return "",0,0,e};return "image/x-icon",img.Bounds().Dx(),img.Bounds().Dy(),nil
 }
 trimmed:=bytes.TrimSpace(bytes.TrimPrefix(data,[]byte{0xef,0xbb,0xbf}))
 if len(trimmed)>0&&trimmed[0]=='<'{
  w,h,e:=validateSVG(trimmed);if e!=nil{return "",0,0,e};return "image/svg+xml",w,h,nil
 }
 cfg,format,e:=image.DecodeConfig(bytes.NewReader(data));if e!=nil||!validDimensions(cfg.Width,cfg.Height){return "",0,0,errors.New("Unsupported image or dimensions exceed limit")}
 mime:=map[string]string{"jpeg":"image/jpeg","png":"image/png","gif":"image/gif","webp":"image/webp"}[format];if mime==""{return "",0,0,errors.New("Unsupported image")}
 if _,_,e=image.Decode(bytes.NewReader(data));e!=nil{return "",0,0,errors.New("Invalid image data")}
 return mime,cfg.Width,cfg.Height,nil
}
func decodeRaster(data []byte,mime string)(image.Image,error){
 if mime=="image/x-icon"{return decodeICO(data)}
 cfg,_,e:=image.DecodeConfig(bytes.NewReader(data));if e!=nil||!validDimensions(cfg.Width,cfg.Height){return nil,errors.New("Invalid image dimensions")}
 img,_,e:=image.Decode(bytes.NewReader(data));return img,e
}
// Only PNG-backed icons are accepted for now; validate every embedded frame.
func decodeICO(data []byte)(image.Image,error){
 if len(data)<6||!bytes.Equal(data[:4],[]byte{0,0,1,0}){return nil,errors.New("Invalid ICO header")}
 count:=int(binary.LittleEndian.Uint16(data[4:6]));if count<1||count>32||len(data)<6+16*count{return nil,errors.New("Invalid ICO directory")}
 var largest image.Image;best:=0
 for i:=0;i<count;i++{
  entry:=data[6+i*16:6+(i+1)*16];size:=int64(binary.LittleEndian.Uint32(entry[8:12]));offset:=int64(binary.LittleEndian.Uint32(entry[12:16]))
  if size<=0||offset<int64(6+16*count)||offset+size>int64(len(data)){return nil,errors.New("Invalid ICO entry")}
  raw:=data[offset:offset+size];cfg,e:=png.DecodeConfig(bytes.NewReader(raw));if e!=nil||cfg.Width<1||cfg.Height<1||cfg.Width>256||cfg.Height>256{return nil,errors.New("Only PNG-backed ICO entries up to 256px are supported")}
  dw,dh:=int(entry[0]),int(entry[1]);if dw==0{dw=256};if dh==0{dh=256};if cfg.Width!=dw||cfg.Height!=dh{return nil,errors.New("ICO dimensions mismatch")}
  img,e:=png.Decode(bytes.NewReader(raw));if e!=nil{return nil,e};if cfg.Width*cfg.Height>best{best=cfg.Width*cfg.Height;largest=img}
 };return largest,nil
}
var svgElements=map[string]bool{"svg":true,"g":true,"path":true,"rect":true,"circle":true,"ellipse":true,"line":true,"polyline":true,"polygon":true,"title":true,"desc":true}
var svgAttrs=map[string]bool{"width":true,"height":true,"viewBox":true,"preserveAspectRatio":true,"x":true,"y":true,"x1":true,"x2":true,"y1":true,"y2":true,"cx":true,"cy":true,"r":true,"rx":true,"ry":true,"d":true,"points":true,"fill":true,"stroke":true,"stroke-width":true,"fill-rule":true,"clip-rule":true,"stroke-linecap":true,"stroke-linejoin":true,"stroke-miterlimit":true,"stroke-dasharray":true,"stroke-dashoffset":true,"opacity":true,"fill-opacity":true,"stroke-opacity":true,"transform":true}
func validateSVG(data []byte)(int,int,error){
 if len(data)>512<<10{return 0,0,errors.New("SVG exceeds safe size limit")}
 d:=xml.NewDecoder(bytes.NewReader(data));d.Strict=true;depth,nodes,w,h:=0,0,0,0;root:=false;closed:=false
 for{
  tok,e:=d.Token();if e==io.EOF{break};if e!=nil{return 0,0,e}
  switch x:=tok.(type){
  case xml.StartElement:
   if closed||!svgElements[x.Name.Local]||(x.Name.Space!=""&&x.Name.Space!="http://www.w3.org/2000/svg"){return 0,0,errors.New("Unsafe SVG element")}
   if depth==0{if root||x.Name.Local!="svg"{return 0,0,errors.New("Invalid SVG root")};root=true}else if x.Name.Local=="svg"{return 0,0,errors.New("Nested SVG unsupported")}
   depth++;nodes++;if depth>32||nodes>4096||len(x.Attr)>64{return 0,0,errors.New("SVG complexity exceeds limit")}
   seen:=map[xml.Name]bool{};for _,attr:=range x.Attr{
    if seen[attr.Name]{return 0,0,errors.New("Duplicate SVG attribute")};seen[attr.Name]=true
    if attr.Name.Space==""&&attr.Name.Local=="xmlns"&&depth==1&&attr.Value=="http://www.w3.org/2000/svg"{continue}
    if attr.Name.Space!=""||!svgAttrs[attr.Name.Local]||len(attr.Value)>65536{return 0,0,errors.New("Unsafe SVG attribute")}
    v:=strings.ToLower(attr.Value);if strings.ContainsAny(v,":\\<>;&")||strings.Contains(v,"url")||strings.Contains(v,"javascript")||strings.Contains(v,"var("){return 0,0,errors.New("Unsafe SVG attribute value")}
    if attr.Name.Local=="fill"||attr.Name.Local=="stroke"{for _,c:=range v{if !unicode.IsLetter(c)&&!unicode.IsDigit(c)&&!strings.ContainsRune("#(),.% -",c){return 0,0,errors.New("Unsafe SVG paint")}}}
    if depth==1&&(attr.Name.Local=="width"||attr.Name.Local=="height"){n,e:=strconv.ParseFloat(strings.TrimSuffix(attr.Value,"px"),64);if e==nil&&n>0&&n<=16000{if attr.Name.Local=="width"{w=int(n)}else{h=int(n)}}}
   }
  case xml.EndElement:depth--;if depth==0{closed=true}
  case xml.CharData:if depth==0&&strings.TrimSpace(string(x))!=""{return 0,0,errors.New("Invalid SVG text")}
  case xml.Comment:
  case xml.ProcInst:if root||x.Target!="xml"{return 0,0,errors.New("SVG processing instruction rejected")}
  default:return 0,0,errors.New("SVG directives are not allowed")
  }
 }
 if !root||!closed||depth!=0{return 0,0,errors.New("Incomplete SVG")}
 if w>0&&h>0&&!validDimensions(w,h){return 0,0,errors.New("SVG dimensions exceed limit")}
 return w,h,nil
}
// Remove EXIF payloads without changing raster pixels. Other metadata is not promised removed.
func stripExif(data []byte,mime string)([]byte,error){
 switch mime{
 case "image/jpeg":
  if len(data)<2{return nil,errors.New("Invalid JPEG")}
  out:=append([]byte{},data[:2]...);p:=2
  for p<len(data){
   start:=p;if data[p]!=0xff{return nil,errors.New("Invalid JPEG marker")};for p<len(data)&&data[p]==0xff{p++};if p>=len(data){return nil,errors.New("Invalid JPEG")}
   marker:=data[p];p++
   if marker==0xda||marker==0xd9{return append(out,data[start:]...),nil}
   if marker==1||(marker>=0xd0&&marker<=0xd7){out=append(out,data[start:p]...);continue}
   if p+2>len(data){return nil,errors.New("Invalid JPEG segment")};n:=int(binary.BigEndian.Uint16(data[p:p+2]));if n<2||p+n>len(data){return nil,errors.New("Invalid JPEG segment")}
   // All APP1 segments (EXIF and XMP) are stripped.
   if marker!=0xe1{out=append(out,data[start:p+n]...)};p+=n
  };return nil,errors.New("Incomplete JPEG")
 case "image/png":
  if len(data)<8{return nil,errors.New("Invalid PNG")};out:=append([]byte{},data[:8]...)
  for p:=8;p<len(data);{
   if p+12>len(data){return nil,errors.New("Invalid PNG chunk")};n:=int64(binary.BigEndian.Uint32(data[p:p+4]))+12;if n>int64(len(data)-p){return nil,errors.New("Invalid PNG chunk")}
   kind:=string(data[p+4:p+8]);if kind!="eXIf"{out=append(out,data[p:p+int(n)]...)};p+=int(n);if kind=="IEND"{return out,nil}
  };return nil,errors.New("Incomplete PNG")
 case "image/webp":
  if len(data)<12||string(data[:4])!="RIFF"||string(data[8:12])!="WEBP"{return nil,errors.New("Invalid WebP")}
  end:=int64(binary.LittleEndian.Uint32(data[4:8]))+8;if end!=int64(len(data)){return nil,errors.New("Invalid WebP size")}
  out:=append([]byte{},data[:12]...);for p:=12;p<len(data);{
   if p+8>len(data){return nil,errors.New("Invalid WebP chunk")};n:=int64(binary.LittleEndian.Uint32(data[p+4:p+8]));span:=8+n+(n%2);if span>int64(len(data)-p){return nil,errors.New("Invalid WebP chunk")}
   kind:=string(data[p:p+4]);if kind!="EXIF"{start:=len(out);out=append(out,data[p:p+int(span)]...);if kind=="VP8X"&&n>=10{out[start+8]&=^byte(0x08)}};p+=int(span)
  };binary.LittleEndian.PutUint32(out[4:8],uint32(len(out)-8));return out,nil
 default:return data,nil
 }
}
func(a *app) processUpload(f staged)(staged,error){
 mode:=a.setting("compressionMode","original");strip:=a.setting("stripEXIF","false")=="true"
 if mode=="original"&&!strip{return f,nil}
 data,e:=os.ReadFile(f.path);if e!=nil{return f,e};original:=data
 if strip{data,e=stripExif(data,f.mime);if e!=nil{return f,e}}
 // Preserve GIF and animated WebP; do not silently flatten animations.
 if mode!="original"&&(f.mime=="image/jpeg"||f.mime=="image/png"){
  // APNG has an acTL chunk; preserve animation and avoid flattening it.
  if f.mime!="image/png"||!bytes.Contains(data,[]byte("acTL")){
   img,e:=decodeRaster(data,f.mime);if e!=nil{return f,e}
   var out bytes.Buffer;quality:=a.intSetting("webpQuality",80);webpEncodeMu.Lock();e=webpenc.Encode(&out,img,webpenc.Options{Quality:quality,Method:3});webpEncodeMu.Unlock();if e!=nil{return f,e}
   if mode=="webp"||out.Len()<len(data){data=out.Bytes()}
  }
 }
 if bytes.Equal(original,data){return f,nil}
 if int64(len(data))>maxFile{return f,errors.New("Processed file exceeds limit")}
 mime,w,h,e:=validatePicture(data);if e!=nil{return f,e}
 tmp,e:=os.CreateTemp(filepath.Join(a.dir,"staging"),"processed-");if e!=nil{return f,e}
 _,e=tmp.Write(data);ce:=tmp.Close();if e==nil{e=ce};if e!=nil{os.Remove(tmp.Name());return f,e}
 return staged{path:tmp.Name(),name:f.name,mime:mime,size:int64(len(data)),hash:hashBytes(data),width:w,height:h},nil
}
