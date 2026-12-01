package main

import (
    "context"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
    "time"
)

func TestPreviewSegmentCopyEligibility(t *testing.T) {
    good:=editMedia{}
    good.Format.Name="mov,mp4,m4a,3gp,3g2,mj2"
    good.Format.Duration="8.000000"
    good.Streams=[]editStream{
        {Index:0,Type:"video",Codec:"h264",Pixel:"yuv420p",Width:720,Height:1280,
          Profile:"High",FieldOrder:"progressive",FrameRate:"30/1",Rate:"30/1",SAR:"1:1",FrameCount:"240"},
        {Index:1,Type:"audio",Codec:"aac",Profile:"LC",SampleRate:"48000",Channels:2},
    }
    if !segmentCopyVideoEligible(good,"section.mp4",false,true) {t.Fatal("compatible section should be eligible")}
    if segmentCopyVideoEligible(good,"section.mp4",true,true) {t.Fatal("full-source seeking must be encoded")}
    if segmentCopyVideoEligible(good,"section.mkv",false,true) {t.Fatal("unknown container must use fallback")}
    if segmentCopyVideoEligible(good,"section.mp4",false,false) {t.Fatal("silent source cannot use copy path")}
    for _,change:=range []func(*editMedia){
        func(m *editMedia){m.Streams[0].Codec="hevc"},
        func(m *editMedia){m.Streams[0].FrameRate="24/1"},
        func(m *editMedia){m.Streams[0].Rate="60/1"},
        func(m *editMedia){m.Streams[0].Pixel="yuv420p10le"},
        func(m *editMedia){m.Streams[0].Transfer="smpte2084"},
        func(m *editMedia){m.Streams[0].FieldOrder="tt"},
        func(m *editMedia){m.Streams[0].SAR="4:3"},
        func(m *editMedia){m.Streams[0].FrameCount="N/A"},
        func(m *editMedia){m.Streams=append(m.Streams,m.Streams[0])},
    }{
        m:=good;m.Streams=append([]editStream(nil),good.Streams...);change(&m)
        if segmentCopyVideoEligible(m,"section.mp4",false,true){t.Fatal("incompatible metadata accepted")}
    }
    if !segmentCopyOutputMatches(good,good,"out.mp4",8){t.Fatal("valid compatible result rejected")}
    if segmentCopyOutputMatches(good,good,"out.mp4",7){t.Fatal("wrong duration accepted")}
    dropped:=good;dropped.Streams=append([]editStream(nil),good.Streams...);dropped.Streams[0].FrameCount="239"
    if segmentCopyOutputMatches(good,dropped,"out.mp4",8){t.Fatal("dropped video frame accepted")}
    bad:=good;bad.Streams=append([]editStream(nil),good.Streams...);bad.Streams[1].Profile="HE-AAC"
    if segmentCopyOutputMatches(good,bad,"out.mp4",8){t.Fatal("non-LC audio accepted")}
}

func segmentDecodedHashes(t *testing.T,ff,path string) string {
    t.Helper()
    data,err:=exec.Command(ff,"-v","error","-i",path,"-map","0:v:0","-an","-f","framemd5","-").Output()
    if err!=nil {t.Fatal(err)}
    hashes:=[]string{}
    for _,line:=range strings.Split(string(data),"\n"){
        if strings.TrimSpace(line)==""||strings.HasPrefix(line,"#"){continue}
        fields:=strings.Split(line,",")
        if len(fields)>0{hashes=append(hashes,strings.TrimSpace(fields[len(fields)-1]))}
    }
    return strings.Join(hashes,"\n")
}

func TestSegmentFFmpegCompatibleCopyPreservesFrames(t *testing.T) {
    if os.Getenv("CLIPCATCH_SEGMENT_MEDIA_TEST")!="1"{t.Skip("local FFmpeg fixture opt-in")}
    if runtime.GOOS=="windows"{t.Skip("CI integration runs on Linux; Windows native tests run separately")}
    ff,err:=exec.LookPath("ffmpeg");if err!=nil{t.Skip("FFmpeg unavailable")}
    root:=t.TempDir();source:=filepath.Join(root,"source.mp4")
    data,err:=exec.Command(ff,"-v","error","-y","-f","lavfi","-i","testsrc2=size=720x1280:rate=30",
        "-f","lavfi","-i","sine=frequency=440:sample_rate=48000","-t","8",
        "-c:v","libx264","-preset","veryfast","-crf","18","-g","120","-pix_fmt","yuv420p",
        "-c:a","aac","-b:a","128k","-ar","48000","-ac","2",source).CombinedOutput()
    if err!=nil{t.Fatalf("fixture: %v: %s",err,data)}
    a:=newApp(filepath.Join(root,"data"),filepath.Join(root,"out"))
    if err=os.MkdirAll(a.dataDir,0700);err!=nil{t.Fatal(err)}
    ctx,cancel:=context.WithTimeout(context.Background(),time.Minute);defer cancel()
    info,err:=inspectEditMedia(ctx,ff,source)
    if err!=nil||!segmentCopyVideoEligible(info,source,false,true){t.Fatalf("test fixture is not eligible: %v %+v",err,info)}
    start:=time.Now()
    out,err:=a.renderSegmentClip(ctx,"copy-frames",ff,source,&segmentSpec{Start:0,End:8,Kind:"clip"},8,true)
    if err!=nil{t.Fatal(err)}
    t.Logf("copy path including compatibility probes and publication: %s",time.Since(start))
    if err=verifySegmentMP4(ctx,ff,out,8,true);err!=nil{t.Fatal(err)}
    before,after:=segmentDecodedHashes(t,ff,source),segmentDecodedHashes(t,ff,out)
    if before==""||before!=after{t.Fatal("compatible fast path changed or dropped decoded video frames")}
    t.Log("PASS: all decoded frames preserved; AAC remains normalized")
}
