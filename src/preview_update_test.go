package main

import (
    "encoding/json"
    "math"
    "strings"
    "testing"
)

func previewReleaseFixture(version string)githubRelease{
    tag:=previewReleasePrefix+version
    base:="https://github.com/"+clipCatchReleaseRepo+"/releases/download/"+tag+"/"
    raw:=map[string]any{
      "tag_name":tag,"prerelease":true,"draft":false,"body":"Preview release notes",
      "assets":[]map[string]any{
        {"name":previewAssetName,"browser_download_url":base+previewAssetName,
          "size":8*1024*1024,"digest":"sha256:"+strings.Repeat("a",64)},
        {"name":"SHA256SUMS","browser_download_url":base+"SHA256SUMS","size":92},
        {"name":"SOURCE-COMMIT.txt","browser_download_url":base+"SOURCE-COMMIT.txt","size":42},
      },
    }
    b,_:=json.Marshal(raw)
    var r githubRelease
    if e:=json.Unmarshal(b,&r);e!=nil{panic(e)}
    return r
}
func TestPreviewReleaseChannelAndVersions(t *testing.T){
    old:=appChannel;appChannel="preview";defer func(){appChannel=old}()
    versions:=[]githubRelease{
      previewReleaseFixture("2.0.1-test.10"),previewReleaseFixture("2.0.1-test.13"),
      previewReleaseFixture("2.0.1-test.12"),{TagName:"v3.0.0",Prerelease:false},
      {TagName:"test2-v2.0.1-test.999",Prerelease:true},
    }
    best,e:=selectLatestPreview(versions)
    if e!=nil||best.Version!="2.0.1-test.13"{t.Fatalf("Preview prerelease picker failed: %+v %v",best,e)}
    if e:=validatePreviewUpdate(best);e!=nil{t.Fatal(e)}
    if !releaseCacheValid(best){t.Fatal("Verified Preview cache was rejected")}
    if runtimeUpdateAssetName()!=previewAssetName{t.Fatal("Preview must never select TEST2 or stable binary")}
    if compareRuntimeVersions("2.0.1-test.13","2.0.1-test.12")<=0{t.Fatal("new Preview not detected")}
    if _,e:=parseTrialRelease(versions[1]);e==nil{t.Fatal("Preview was accepted by TEST2 parser")}
    if _,e:=parseGithubRelease(versions[1]);e==nil{t.Fatal("Preview was accepted by stable parser")}
    bad:=previewReleaseFixture("2.0.1-test.14")
    bad.Assets[0].BrowserDownloadURL="https://github.com/SIWON-MARKETING/clipcatch/releases/download/test2-v2.0.1-test.14/ClipCatch-Test2.exe"
    if _,e:=parsePreviewRelease(bad);e==nil{t.Fatal("Cross-channel executable URL was accepted")}
    bad=previewReleaseFixture("2.0.1-test.14")
    bad.Assets[0].Digest="sha256:not-a-valid-digest"
    if _,e:=parsePreviewRelease(bad);e==nil{t.Fatal("Invalid Preview SHA-256 accepted")}
    bad=previewReleaseFixture("2.0.1-test.14")
    bad.Prerelease=false
    if _,e:=parsePreviewRelease(bad);e==nil{t.Fatal("Stable or draft releases must be rejected")}
}
func TestPreviewCaptionAutoRisesAfterFontEditAndCenterButton(t *testing.T){
    one:=&segmentSpec{Start:0,End:10,Kind:"carousel",Caption:"첫 줄",
      Advanced:true,Size:92,Color:"#c83264",X:50,Y:72,Position:"auto",Fit:"cover"}
    three:=&segmentSpec{Start:0,End:10,Kind:"carousel",Caption:"첫 줄\n둘째 줄\n셋째 줄",
      Advanced:true,Size:92,Color:"#c83264",X:50,Y:72,Position:"auto",Fit:"cover"}
    if e:=one.validate();e!=nil{t.Fatal(e)}
    if e:=three.validate();e!=nil{t.Fatal(e)}
    _,_,top1,photo1,e:=segmentBodyLayout(one);if e!=nil{t.Fatal(e)}
    _,_,top3,photo3,e:=segmentBodyLayout(three);if e!=nil{t.Fatal(e)}
    if top3>=top1||photo3>=photo1{t.Fatalf("Extra lines did not rise: %d,%d -> %d,%d",top1,photo1,top3,photo3)}
    size:=92
    spacing:=int(math.Round(float64(size)*1.2))
    if got:=carouselCaptionTop(three,top3,3,spacing);got!=top3{
        t.Fatalf("Advanced colors/fonts pinned caption away from bottom panel: got %d want %d",got,top3)
    }
    three.Position="center"
    if got:=carouselCaptionTop(three,top3,3,spacing);got!=top3{
        t.Fatalf("Center button moved caption out of bottom body zone: %d want %d",got,top3)
    }
    three.Position="dangerous"
    if e:=three.validate();e==nil{t.Fatal("Unsupported position mode accepted")}
}
