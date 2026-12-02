package main

import (
    "context"
    "encoding/json"
    "math"
    "net/http"
    "net/http/httptest"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"
    "testing"
    "time"
)

func TestAssemblySectionOutputLimit(t *testing.T) {
    media:=siteVideoMetadata{Formats:[]siteVideoFormat{{Protocol:"m3u8_native",URL:"https://m.webcast.go.kr/vod/a.mp4/playlist.m3u8"}}}
    j:=&Job{URL:"https://w3.assembly.go.kr/main/player.do?mc=10&ct1=22&ct2=439&ct3=11",Segment:&segmentSpec{Start:5,End:13,Kind:"clip"}}
    flags:=strings.Join(siteMediaDownloadFlagsForJob(media,j)," ")
    if !strings.Contains(flags,"--downloader-args ffmpeg_o:-t 8"){t.Fatal(flags)}
    for _,other:=range []*Job{nil,{URL:j.URL},{URL:j.URL,Segment:j.Segment,SegmentFallback:true},{URL:"https://clip.naver.com/contents?mediaId=x",Segment:j.Segment}} {
        if strings.Contains(strings.Join(siteMediaDownloadFlagsForJob(media,other)," "),"ffmpeg_o:"){t.Fatal("unrelated/full source was duration-limited")}
    }
    for _,v:=range []float64{7.5,8,8.5} {
        if !assemblySectionDurationMatches(j.Segment,v){t.Fatal(v)}
    }
    for _,v:=range []float64{0,4,7.49,8.51,15,math.NaN(),math.Inf(1)} {
        if assemblySectionDurationMatches(j.Segment,v){t.Fatal("wrong duration accepted",v)}
    }
}

// Real yt-dlp + FFmpeg HLS test. Local, known color transitions prove that
// the output limit did not simply turn a failed nonzero seek into the first
// two seconds of the recording. No public recording or tokens are retained.
func TestSegmentFFmpegAssemblyHLSExactRange(t *testing.T) {
    if os.Getenv("CLIPCATCH_SEGMENT_MEDIA_TEST")!="1" {t.Skip("section media regression opt-in")}
    if runtime.GOOS=="windows" {t.Skip("Linux fixture; native Windows uses separate media tests")}
    ff,e:=exec.LookPath("ffmpeg");if e!=nil{t.Fatal(e)}
    dlp,e:=exec.LookPath("yt-dlp");if e!=nil{t.Fatal(e)}
    root:=t.TempDir()
    hls:=filepath.Join(root,"hls");if e=os.Mkdir(hls,0700);e!=nil{t.Fatal(e)}
    ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
    command:=exec.CommandContext(ctx,ff,"-nostdin","-v","error","-y",
        "-f","lavfi","-i","color=c=red:s=160x90:r=30:d=4",
        "-f","lavfi","-i","color=c=green:s=160x90:r=30:d=4",
        "-f","lavfi","-i","color=c=blue:s=160x90:r=30:d=4",
        "-f","lavfi","-i","sine=frequency=440:sample_rate=48000",
        "-filter_complex","[0:v][1:v][2:v]concat=n=3:v=1:a=0[v]",
        "-map","[v]","-map","3:a:0","-t","12",
        "-c:v","libx264","-preset","ultrafast","-pix_fmt","yuv420p","-g","60","-sc_threshold","0",
        "-c:a","aac","-f","hls","-hls_time","2","-hls_playlist_type","vod",
        "-hls_segment_filename",filepath.Join(hls,"part%03d.ts"),filepath.Join(hls,"index.m3u8"))
    if data,e:=command.CombinedOutput();e!=nil{t.Fatalf("HLS fixture: %v %s",e,data)}
    server:=httptest.NewServer(http.FileServer(http.Dir(hls)));defer server.Close()
    page:="https://w3.assembly.go.kr/main/player.do?mc=10&ct1=22&ct2=439&ct3=11"
    meta:=siteVideoMetadata{Formats:[]siteVideoFormat{{FormatID:"hls",URL:server.URL+"/index.m3u8",Ext:"mp4",Protocol:"m3u8_native",VCodec:"avc1",ACodec:"mp4a.40.2"}}}
    info,err:=json.Marshal(map[string]any{"id":"fixture","title":"fixture","_type":"video","extractor":"ClipCatchSite","extractor_key":"ClipCatchSite","webpage_url":page,"ext":"mp4","formats":meta.Formats})
    if err!=nil{t.Fatal(err)}
    infoPath:=filepath.Join(root,"fixture.info.json");if e=os.WriteFile(infoPath,info,0600);e!=nil{t.Fatal(e)}
    j:=&Job{ID:"fixture",URL:page,Segment:&segmentSpec{Start:5,End:7,Kind:"clip"}}
    args:=[]string{"--ignore-config","--no-playlist","--ffmpeg-location",filepath.Dir(ff),
        "-f","bv*+ba/b","-P",root,"-o","section.%(ext)s","--download-sections","*00:00:05-00:00:07","--force-keyframes-at-cuts"}
    args=append(args,siteMediaDownloadFlagsForJob(meta,j)...)
    args=append(args,"--load-info-json",infoPath)
    if data,e:=exec.CommandContext(ctx,dlp,args...).CombinedOutput();e!=nil{t.Fatalf("local HLS download: %v %s",e,data)}
    output:=filepath.Join(root,"section.mp4")
    duration,audio,e:=probeSegmentVideo(ctx,ff,output)
    if e!=nil||!audio||!assemblySectionDurationMatches(j.Segment,duration){t.Fatalf("wrong HLS output: %.3f audio=%t %v",duration,audio,e)}
    for _,offset:=range []string{"0.1","1.5"} {
        rgb,e:=exec.CommandContext(ctx,ff,"-v","error","-ss",offset,"-i",output,"-map","0:v:0",
            "-vf","scale=1:1","-frames:v","1","-pix_fmt","rgb24","-f","rawvideo","-").Output()
        if e!=nil||len(rgb)!=3{t.Fatalf("cannot inspect frame %s: %v",offset,e)}
        if int(rgb[1])<int(rgb[0])+30||int(rgb[1])<int(rgb[2])+30{t.Fatalf("incorrect seek at %s: %v, expected green 4-8s",offset,rgb)}
    }
    t.Logf("PASS: nonzero HLS section 5-7s has correct scene, %.3fs duration and audio",duration)
}
