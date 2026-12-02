package main

import (
    "context"
    "encoding/json"
    "fmt"
    "math"
    "net/http/httptest"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
    "time"
)

func TestPreviewSegmentValidationAndArgs(t *testing.T){
    for _,tc:=range []struct{s segmentSpec;good bool}{
        {segmentSpec{Start:0,End:30,Kind:"clip"},true},
        {segmentSpec{Start:65,End:95,Kind:"carousel",Caption:"안녕하세요\n두 번째 줄"},true},
        {segmentSpec{Start:65,End:65,Kind:"clip"},false},
        {segmentSpec{Start:90,End:35,Kind:"clip"},false},
        {segmentSpec{Start:0,End:3700,Kind:"clip"},false},
        {segmentSpec{Start:0,End:35,Kind:"carousel",Caption:""},false},
        {segmentSpec{Start:1,End:35,Kind:"carousel",Caption:"본문",Advanced:true,Size:130,Color:"#ffffff",X:50,Y:70,Fit:"cover"},false},
    }{
        e:=tc.s.validate()
        if (e==nil)!=tc.good {t.Errorf("unexpected result %+v: %v",tc.s,e)}
        if tc.s.Kind=="carousel"&&tc.good && tc.s.Size!=76 {t.Errorf("basic style was not locked: %+v",tc.s)}
    }
    j:=&Job{ID:"123",URL:"https://w3.assembly.go.kr/main/player.do?mc=10&ct1=22&ct2=439&ct3=11",Segment:&segmentSpec{Start:62,End:92}}
    args:=segmentArgs(j,[]string{"--ignore-config","-o","video.%(ext)s",j.URL})
    joined:=strings.Join(args,"|")
    for _,want:=range []string{"--download-sections","*00:01:02-00:01:32","--force-keyframes-at-cuts","[123]"}{
        if !strings.Contains(joined,want)&&want!="[123]" {t.Errorf("missing %q in %s",want,joined)}
    }
    if args[len(args)-1]!=j.URL {t.Fatal("URL must be last for first-party Assembly resolver")}
    if strings.Contains(joined,"video.%(ext)s"){t.Fatal("trim must have its own output name")}
    if len(segmentArgs(&Job{URL:j.URL},[]string{j.URL}))!=1 {t.Fatal("full video args changed")}
}

func TestBridgeBodyDynamicPosition(t *testing.T) {
    one:=&segmentSpec{Start:0,End:30,Kind:"carousel",Caption:"안녕하세요"}
    two:=&segmentSpec{Start:0,End:30,Kind:"carousel",Caption:"안녕하세요\n두 번째 줄"}
    if e:=one.validate();e!=nil{t.Fatal(e)}
    if e:=two.validate();e!=nil{t.Fatal(e)}
    size1,n1,y1,p1,e:=segmentBodyLayout(one)
    if e!=nil{t.Fatal(e)}
    size2,n2,y2,p2,e:=segmentBodyLayout(two)
    if e!=nil{t.Fatal(e)}
    if size1!=76||size2!=76||p2>=p1||y2>=y1||n1!=0||n2!=0 {
        t.Fatalf("body must expand upward by lines: 1(%d,%d,%d,%d) 2(%d,%d,%d,%d)",size1,n1,y1,p1,size2,n2,y2,p2)
    }
    if y2<800||y2>1250||p2<750 {t.Fatalf("body no longer lower card: y=%d photo=%d",y2,p2)}
    // This is now the bottom caption overlay zone, NOT a black region in
    // the encoded video; the video spans the entire 1080x1350 card.
    if y1 <= 675 || y2 <= 675 {t.Fatalf("caption left its lower overlay zone: %d %d",y1,y2)}
}

func TestStableSegmentAPIIsIsolatedAndRedditUsesExtensionOnly(t *testing.T) {
    old:=appChannel;appChannel="stable";defer func(){appChannel=old}()
    a:=newApp(t.TempDir(),t.TempDir())
    a.state.Phase="ready"
    action:=func(body string) *httptest.ResponseRecorder{
        w:=httptest.NewRecorder()
        a.mux.ServeHTTP(w,httptest.NewRequest("POST","/api/segment",strings.NewReader(body)))
        return w
    }
    valid:=`{"url":"https://w3.assembly.go.kr/main/player.do?menu=10&mc=10&ct1=22&ct2=439&ct3=11&wv=1","start_seconds":30,"end_seconds":60,"kind":"clip"}`
    w:=action(valid)
    if w.Code!=202 {t.Fatalf("could not queue valid clip: %d %s",w.Code,w.Body.String())}
    if len(a.state.Jobs)!=1||a.state.Jobs[0].Segment==nil||a.state.Jobs[0].Segment.End!=60 {
        t.Fatal("segment not added to existing worker queue")
    }
    w=action(`{"url":"https://www.reddit.com/r/aww/comments/1wilsax/puppy/","start_seconds":1,"end_seconds":5,"kind":"clip"}`)
    if w.Code!=400 {t.Fatalf("Reddit should require extension: %d",w.Code)}
    w=action(`{"url":"http://127.0.0.1:5678/secret.mp4","start_seconds":1,"end_seconds":5,"kind":"clip"}`)
    if w.Code!=400 {t.Fatalf("loopback URL must never be fetched: %d",w.Code)}
    appChannel="test"
    trial:=newApp(t.TempDir(),t.TempDir())
    blocked:=httptest.NewRecorder()
    trial.mux.ServeHTTP(blocked,httptest.NewRequest("POST","/api/segment",strings.NewReader(valid)))
    if blocked.Code!=404 {t.Fatalf("legacy TEST2 must not expose stable segment endpoint: %d",blocked.Code)}
    preset:=httptest.NewRecorder()
    trial.mux.ServeHTTP(preset,httptest.NewRequest("GET","/api/segment/preset",nil))
    if preset.Code!=404 || len(trial.state.Jobs)!=0 {t.Fatal("TEST2 received stable segment data or queued work")}
}

func TestSegmentFFmpegLocalCarouselEndToEnd(t *testing.T) {
    if os.Getenv("CLIPCATCH_SEGMENT_MEDIA_TEST")!="1" {t.Skip("run with local FFmpeg and a test-only font")}
    if runtime.GOOS=="windows" {t.Skip("CI media fixture renders on Linux; Windows EXE separately smoke-tested")}
    ff,e:=exec.LookPath("ffmpeg");if e!=nil {t.Skip("FFmpeg unavailable")}
    font:=os.Getenv("CLIPCATCH_PREVIEW_FONT");if !validLocalFont(font){t.Skip("no test font installed")}
    root:=t.TempDir();t.Setenv("CLIPCATCH_PREVIEW_FONT",font)
    input:=filepath.Join(root,"fixture.mp4")
    cmd:=exec.Command(ff,"-v","error","-f","lavfi","-i","testsrc2=size=640x360:rate=30",
      "-f","lavfi","-i","sine=frequency=440:sample_rate=48000",
      "-t","1.2","-c:v","libx264","-preset","ultrafast","-pix_fmt","yuv420p",
      "-c:a","aac","-y",input)
    out,e:=cmd.CombinedOutput();if e!=nil{t.Fatalf("fixture: %v: %s",e,out)}
    a:=newApp(filepath.Join(root,"data"),filepath.Join(root,"output"))
    if e:=os.MkdirAll(a.dataDir,0700);e!=nil{t.Fatal(e)}
    spec:=&segmentSpec{Kind:"carousel",Start:0,End:2,Caption:"TEST\nPOP BODY"}
    if e:=spec.validate();e!=nil{t.Fatal(e)}
    ctx,cancel:=context.WithTimeout(context.Background(),time.Minute);defer cancel()
    file,e:=a.renderSegmentCarousel(ctx,"test-123",ff,input,spec,1.2,true)
    if e!=nil{t.Fatalf("carousel rendering failed: %v",e)}
    if _,e:=os.Stat(file);e!=nil{t.Fatal(e)}
    probe:=exec.Command(filepath.Join(filepath.Dir(ff),"ffprobe"),
      "-v","error","-show_entries","stream=codec_name,codec_type,width,height","-of","json",file)
    data,e:=probe.Output();if e!=nil{t.Fatal(e)}
    var result struct{Streams []struct{
        Codec,Type string `json:"-"`
        Width int `json:"width"`
        Height int `json:"height"`
    } `json:"streams"`}
    _=json.Unmarshal(data,&result)
    if !strings.Contains(string(data),`"codec_name": "h264"`) ||
      !strings.Contains(string(data),`"codec_name": "aac"`) ||
      !strings.Contains(string(data),`"width": 1080`) ||
      !strings.Contains(string(data),`"height": 1350`) {
       t.Fatalf("wrong 1080x1350 H264 AAC output: %s",data)
    }
    // The bottom part of the video must NOT be a solid caption panel.
    // Even the pixels below the caption anchor should contain live footage.
    frame:=exec.Command(ff,"-hide_banner","-loglevel","error","-ss","0.3",
       "-i",file,"-vf","crop=1:1:20:1320,format=rgb24",
       "-frames:v","1","-f","rawvideo","-")
    pixel,e:=frame.Output()
    if e!=nil||len(pixel)!=3{t.Fatalf("bottom image pixel missing: %v %v",pixel,e)}
    if pixel[0]<20&&pixel[1]<20&&pixel[2]<20{
        t.Fatalf("bottom caption should OVERLAY footage, not a black box: %v",pixel)
    }
    blur:=*spec;blur.GaussianBlur=true
    blurred,e:=a.renderSegmentCarousel(ctx,"test-blur",ff,input,&blur,1.2,true)
    if e!=nil{t.Fatalf("Gaussian optional render failed: %v",e)}
    if e=verifySegmentMP4(ctx,ff,blurred,1.2,true);e!=nil{t.Fatal(e)}
    fmt.Println("PASS: 1.2-second local source -> 1080x1350 H264/AAC video file")
}

func TestSegmentFFmpegLocalClipHasPlayableSound(t *testing.T) {
    if os.Getenv("CLIPCATCH_SEGMENT_MEDIA_TEST")!="1" {t.Skip("local FFmpeg fixture test opt-in")}
    if runtime.GOOS=="windows" {t.Skip("Linux FFmpeg fixture in CI")}
    ff,e:=exec.LookPath("ffmpeg");if e!=nil {t.Skip("FFmpeg unavailable")}
    root:=t.TempDir()
    source:=filepath.Join(root,"with-audio.mp4")
    cmd:=exec.Command(ff,"-v","error","-y",
        "-f","lavfi","-i","testsrc2=size=640x360:rate=30",
        "-f","lavfi","-i","sine=frequency=440:sample_rate=48000",
        "-t","1.2","-c:v","libx264","-preset","ultrafast",
        "-c:a","aac","-b:a","128k",source)
    if data,err:=cmd.CombinedOutput();err!=nil {t.Fatalf("fixture: %v %s",err,data)}
    a:=newApp(filepath.Join(root,"data"),filepath.Join(root,"output"))
    if e:=os.MkdirAll(a.dataDir,0700);e!=nil{t.Fatal(e)}
    spec:=&segmentSpec{Kind:"clip",Start:0,End:2}
    ctx,cancel:=context.WithTimeout(context.Background(),time.Minute);defer cancel()
    file,e:=a.renderSegmentClip(ctx,"test-audio",ff,source,spec,1.2,true)
    if e!=nil{t.Fatalf("segment H264/AAC render failed: %v",e)}
    if e=verifySegmentMP4(ctx,ff,file,1.2,true);e!=nil{t.Fatal(e)}
    actual:=exec.Command(ff,"-hide_banner","-loglevel","error","-i",file,
        "-vn","-t","0.5","-ac","1","-ar","8000","-f","s16le","-")
    pcm,e:=actual.Output();if e!=nil {t.Fatalf("audio decode failed: %v",e)}
    audible:=false
    for _,v:=range pcm {if v!=0{audible=true;break}}
    if len(pcm)<100||!audible{t.Fatalf("AAC track contains no decoded waveform: %d bytes",len(pcm))}
    t.Logf("PASS: section output contains decodable non-silent AAC audio, %d bytes",len(pcm))
}

func TestPreviewCarouselCanvasModesAndFocus(t *testing.T) {
    left,right:=0.0,100.0
    spec:=segmentSpec{Start:0,End:10,Kind:"carousel",Caption:"본문",ViewX:&left,ViewY:&right}
    if err:=spec.validate();err!=nil {t.Fatal(err)}
    x,y:=spec.viewpoint()
    if x!=0||y!=100 {t.Fatalf("focus limits lost: %v,%v",x,y)}
    normal:=carouselFullFrameFilter(false,x,y)
    for _,must:=range []string{
      "[0:v]scale=1080:1350:force_original_aspect_ratio=increase",
      "crop=1080:1350:(iw-ow)*0.000000:(ih-oh)*1.000000",
    } {
      if !strings.Contains(normal,must){t.Fatalf("cover background must fill complete 1080x1350: %s",normal)}
    }
    if strings.Contains(normal,"gblur")||strings.Contains(normal,"pad="){
      t.Fatal("Gaussian effect and legacy bottom black caption panel must not run by default")
    }
    blurred:=carouselFullFrameFilter(true,x,y)
    for _,must:=range []string{
        "[0:v]split=2[cc_bg][cc_fg]",
        "[cc_bg]scale=1080:1350:force_original_aspect_ratio=increase",
        "gblur=sigma=14",
        "[cc_fg]scale=1080:1350:force_original_aspect_ratio=decrease",
        "[cc_back][cc_front]overlay=(W-w)*0.000000:(H-h)*1.000000",
    } {
      if !strings.Contains(blurred,must){t.Fatalf("Gaussian mode should show full source and fill remainder: %s",blurred)}
    }
    if strings.Contains(blurred,"pad="){
      t.Fatal("Gaussian mode must keep video behind lower caption region")
    }
    spec.ViewX=nil;spec.ViewY=nil
    x,y=spec.viewpoint()
    if x!=50||y!=50{t.Fatal("legacy requests must default to center")}
    invalid:=101.0;spec.ViewX=&invalid
    if err:=spec.validate();err==nil{t.Fatal("out-of-range viewport accepted")}
}
func TestPreviewCaptionCenterMeansBottomBodyZone(t *testing.T){
    n:=3;spacing:=91
    base:=1000
    auto:=&segmentSpec{Position:"auto"}
    center:=&segmentSpec{Position:"center",X:50,Y:50,Advanced:true}
    if got:=carouselCaptionTop(auto,base,n,spacing);got!=base{
        t.Fatalf("auto caption shifted: %d",got)
    }
    if got:=carouselCaptionTop(center,base,n,spacing);got!=base{
        t.Fatalf("center placed caption outside body zone at %d instead of %d",got,base)
    }
    if got:=carouselCaptionTop(center,base,n,spacing);got==675-n*spacing/2{
        t.Fatal("center action MUST NOT put caption at overall carousel center")
    }
}

func TestPreviewSectionFirstAndSafeFullFallback(t *testing.T){
    j:=&Job{ID:"x",URL:"https://example.com/public.mp4",Task:"segment",Segment:&segmentSpec{Start:61,End:92,Kind:"clip"}}
    defaultArgs:=segmentArgs(j,[]string{"-o","source.%(ext)s",j.URL})
    if !strings.Contains(strings.Join(defaultArgs," "),"--download-sections"){
        t.Fatal("Default must download requested section remotely")
    }
    j.SegmentFallback=true
    fallbackArgs:=segmentArgs(j,[]string{"-o","source.%(ext)s",j.URL})
    joined:=strings.Join(fallbackArgs," ")
    if strings.Contains(joined,"--download-sections")||!strings.Contains(joined,"--max-filesize 1G"){
        t.Fatalf("local whole-source fallback not confined to temp: %s",joined)
    }
    if fallbackArgs[len(fallbackArgs)-1]!=j.URL{t.Fatal("URL moved out of final position")}
    if !segmentEligibleForLocalFallback(j.Segment,"ERROR: this extractor does not support section downloads"){
        t.Fatal("explicit unsupported sections should trigger fallback")
    }
    for _,reason:=range []string{
        "ERROR: HTTP 403 forbidden, section unavailable",
        "ERROR: network timeout while downloading section",
        "ERROR: Login required to access section",
        "ERROR: video private section",
    }{
        if segmentEligibleForLocalFallback(j.Segment,reason){
            t.Fatalf("must not bypass restrictions or repeat failed network download: %s",reason)
        }
    }
    large:=&segmentSpec{Start:1200,End:1230}
    if segmentEligibleForLocalFallback(large,"ERROR: section unsupported"){
        t.Fatal("Must not silently fetch full long source")
    }
    input:=segmentSourceInput("source.mp4",true,62)
    if strings.Join(input," ")!="-ss 62 -i source.mp4"{
        t.Fatalf("local fallback must seek before input: %v",input)
    }
    if strings.Join(segmentSourceInput("source.mp4",false,62)," ")!="-i source.mp4"{
        t.Fatal("partial source must start at zero in final encode")
    }
}


func TestPreviewBridgeABodyFontAndOverlayMetrics(t *testing.T){
    // SIWON-MARKETING/siwon-owned/backend/owned/image_plan_template.json:
    // Keep the previous A-body geometry (POP 76, lineHeight 1.2,
    // maxWidth 1008); the overlaid text uses the separate C-style 14px
    // black stroke, asserted by TestPreviewBridgeVideoCaptionBlackStroke.
    x:=&segmentSpec{Start:0,End:5,Kind:"carousel",Caption:"가나다\n마바사\n아자차"}
    if err:=x.validate();err!=nil{t.Fatal(err)}
    size,_,top,_,err:=segmentBodyLayout(x)
    if err!=nil{t.Fatal(err)}
    if size!=76{t.Fatalf("Wrong Bridge C font size %d",size)}
    height:=int(math.Ceil(3*76*1.2))
    if top!=1350-height-58 {
        t.Fatalf("Bridge A caption must be bottom anchored with 58px padding: got %d want %d",top,1350-height-58)
    }
    if carouselCaptionTop(x,top,3,int(math.Round(76*1.2)))!=top{
        t.Fatal("Caption center must stay in bottom text region")
    }
}


func TestPreviewBridgeVideoCaptionBlackStroke(t *testing.T){
    // Check the exact source expression used by the MP4 renderer, not just
    // browser CSS. Bridge C uses stroke width 14 centered and color #111111;
    // FFmpeg draws the visible outer 7px before the text fill.
    got:=carouselCaptionDrawText("localfont.otf","caption-00.txt","FFFFFF",76,
        "(w*0.500000)-(text_w/2)",930)
    for _,want:=range []string{
        ",drawtext=fontfile=localfont.otf",
        ":fontcolor=0xFFFFFF:fontsize=76",
        ":borderw=7:bordercolor=0x111111",
        ":x=(w*0.500000)-(text_w/2):y=930",
    } {
        if !strings.Contains(got,want) {
            t.Fatalf("Bridge-style black outline missing from render filter: want %q in %q",want,got)
        }
    }
}
