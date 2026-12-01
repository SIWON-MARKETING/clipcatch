package main

// Opt-in performance experiment. No GPU work is performed by normal app
// launches or the release tests. The same renderer is called for every
// encoder, and no benchmark result changes the app's default encoder.
import (
    "context"
    "fmt"
    "math"
    "os"
    "os/exec"
    "path/filepath"
    "sort"
    "strconv"
    "strings"
    "testing"
    "time"
)

func TestPreviewSegmentEncoderCandidates(t *testing.T) {
    want:=[]string{"-c:v","libx264","-preset","veryfast","-crf","21","-pix_fmt","yuv420p"}
    if strings.Join(segmentCarouselEncoderArgs("cpu"),"|")!=strings.Join(want,"|"){
        t.Fatal("default CPU quality settings changed")
    }
    for name,codec:=range map[string]string{"nvidia":"h264_nvenc","intel":"h264_qsv","amd":"h264_amf"}{
        got:=segmentCarouselEncoderArgs(name)
        if len(got)<2||got[1]!=codec{t.Fatalf("bad benchmark encoder %s: %v",name,got)}
    }
    if segmentCarouselEncoderArgs("unknown")!=nil{t.Fatal("unknown encoder allowed")}
}

func segmentBenchmarkCompatible(ctx context.Context,ff,path string,duration float64) error {
    m,err:=inspectEditMedia(ctx,ff,path)
    if err!=nil{return err}
    p,err:=planEdit(m)
    if err!=nil{return err}
    if !segmentCopyVideoEligible(m,path,false,true)||p.Width!=1080||p.Height!=1350||
        len(p.Audio)!=1||p.Audio[0].Codec!="aac"||p.Audio[0].Profile!="LC"||
        p.Audio[0].SampleRate!="48000"||p.Audio[0].Channels!=2{
        return fmt.Errorf("incompatible carousel output")
    }
    d,err:=strconv.ParseFloat(m.Format.Duration,64)
    if err!=nil||math.Abs(d-duration)>0.2{return fmt.Errorf("unexpected output duration")}
    return nil
}

func segmentBenchmarkSSIM(ctx context.Context,ff,baseline,candidate string) string {
    // Diagnostic similarity to CPU output; not a proof of equal perceptual
    // quality. Visual review against the source is still required.
    out,err:=exec.CommandContext(ctx,ff,"-hide_banner","-nostdin","-i",baseline,"-i",candidate,
        "-lavfi","ssim","-an","-f","null","-").CombinedOutput()
    if err!=nil{return "unavailable"}
    for _,line:=range strings.Split(string(out),"\n"){
        if i:=strings.Index(line,"All:");i>=0{
            fields:=strings.Fields(line[i:])
            if len(fields)>0{return strings.TrimPrefix(fields[0],"All:")}
        }
    }
    return "unavailable"
}

func TestPreviewCarouselHardwareBenchmark(t *testing.T) {
    if os.Getenv("CLIPCATCH_SEGMENT_PERF_TEST")!="1"{t.Skip("explicit hardware experiment only")}
    ff:=os.Getenv("CLIPCATCH_FFMPEG")
    if ff==""{var err error;ff,err=exec.LookPath("ffmpeg");if err!=nil{t.Fatal(err)}}
    if !filepath.IsAbs(ff){var err error;ff,err=filepath.Abs(ff);if err!=nil{t.Fatal(err)}}
    if _,ok:=installedPopFont();!ok{t.Fatal("installed POP or an explicit test font is required")}
    root:=t.TempDir()
    ctx,cancel:=context.WithTimeout(context.Background(),8*time.Minute);defer cancel()
    source:=os.Getenv("CLIPCATCH_SEGMENT_PERF_SOURCE")
    if source==""{
        source=filepath.Join(root,"source.mp4")
        out,err:=exec.CommandContext(ctx,ff,"-v","error","-y","-f","lavfi","-i","testsrc2=size=720x1280:rate=30",
          "-f","lavfi","-i","sine=frequency=440:sample_rate=48000","-t","10",
          "-c:v","libx264","-preset","veryfast","-crf","18","-pix_fmt","yuv420p",
          "-c:a","aac","-b:a","128k","-ar","48000","-ac","2",source).CombinedOutput()
        if err!=nil{t.Fatalf("fixture: %v %s",err,out)}
    }else{
        var err error
        source,err=filepath.Abs(source);if err!=nil{t.Fatal(err)}
    }
    duration,hasAudio,err:=probeSegmentVideo(ctx,ff,source)
    if err!=nil{t.Fatal(err)}
    if duration<3{t.Fatal("benchmark source must be at least 3 seconds")}
    duration=math.Min(duration,10)
    a:=newApp(filepath.Join(root,"data"),filepath.Join(root,"out"))
    if err=os.MkdirAll(a.dataDir,0700);err!=nil{t.Fatal(err)}
    for _,blur:=range []bool{false,true}{
        spec:=&segmentSpec{Kind:"carousel",Start:0,End:int(math.Ceil(duration)),Caption:"본문 테스트\n두 번째 줄",GaussianBlur:blur}
        if err=spec.validate();err!=nil{t.Fatal(err)}
        // Reapply the requested Gaussian mode after validation of basic style.
        spec.GaussianBlur=blur
        var baseline string
        var baseSeconds float64
        for _,encoder:=range []string{"cpu","nvidia","intel","amd"}{
            seconds:=[]float64{}
            var output string
            for i:=0;i<3;i++{
                id:=fmt.Sprintf("bench-%t-%s-%d",blur,encoder,i)
                start:=time.Now()
                output,err=a.renderSegmentCarouselWithEncoder(ctx,id,ff,source,spec,duration,hasAudio,encoder)
                elapsed:=time.Since(start).Seconds()
                if err!=nil{break}
                if err=segmentBenchmarkCompatible(ctx,ff,output,duration);err!=nil{break}
                seconds=append(seconds,elapsed)
            }
            if err!=nil||len(seconds)!=3{
                if encoder=="cpu"{t.Fatalf("CPU baseline failed: %v",err)}
                t.Logf("blur=%t encoder=%s unavailable or invalid output; do not enable (%v)",blur,encoder,err)
                continue
            }
            sort.Float64s(seconds);median:=seconds[1]
            stat,err:=os.Stat(output);if err!=nil{t.Fatal(err)}
            if encoder=="cpu"{
                baseline=output;baseSeconds=median
                t.Logf("blur=%t encoder=cpu median=%.3fs bytes=%d",blur,median,stat.Size())
            }else{
                t.Logf("blur=%t encoder=%s median=%.3fs CPU_speed_ratio=%.2fx bytes=%d SSIM_vs_CPU=%s; manual quality review required",
                  blur,encoder,median,baseSeconds/median,stat.Size(),segmentBenchmarkSSIM(ctx,ff,baseline,output))
            }
        }
    }
}
