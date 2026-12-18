package main

// Preview V2 has its own immutable GitHub prerelease channel. Never accept
// production vX.Y.Z or TEST2 test2-v* executables in this update path.
import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net/http"
    "strings"
    "time"
)

const (
    previewReleasePrefix = "preview-v"
    previewAssetName = "ClipCatch-Preview-V2.exe"
    previewReleaseAPI = "https://api.github.com/repos/" + clipCatchReleaseRepo + "/releases?per_page=50"
)
var errNoPreviewRelease=errors.New("ClipCatch Preview V2 배포판이 아직 공개되지 않았습니다")

func parsePreviewRelease(in githubRelease)(verifiedRelease,error){
    var rel verifiedRelease
    if in.Draft || !in.Prerelease || !strings.HasPrefix(in.TagName,previewReleasePrefix){
        return rel,errors.New("not an official Preview V2 prerelease")
    }
    version:=strings.TrimPrefix(in.TagName,previewReleasePrefix)
    if _,err:=parseTrialVersion(version);err!=nil{return rel,err}
    base:="https://github.com/"+clipCatchReleaseRepo+"/releases/download/"+in.TagName+"/"
    seen:=map[string]bool{}
    rel.Version=version
    rel.Notes=safeReleaseNotes(in.Body)
    rel.ReleaseURL="https://github.com/"+clipCatchReleaseRepo+"/releases/tag/"+in.TagName
    for _,a:=range in.Assets{
        if a.Name!=previewAssetName && a.Name!="SHA256SUMS" {continue}
        if seen[a.Name]{return verifiedRelease{},errors.New("duplicate Preview asset")}
        seen[a.Name]=true
        if a.BrowserDownloadURL!=base+a.Name{return verifiedRelease{},errors.New("unexpected Preview asset URL")}
        switch a.Name {
        case previewAssetName:
            if a.Size<1024*1024||a.Size>100*1024*1024{return verifiedRelease{},errors.New("invalid Preview EXE size")}
            rel.BinaryURL=a.BrowserDownloadURL
            if a.Digest!=""{
                value:=strings.TrimPrefix(a.Digest,"sha256:")
                if !strings.HasPrefix(a.Digest,"sha256:")||len(value)!=64||!shaRE.MatchString(value){
                    return verifiedRelease{},errors.New("invalid Preview SHA-256")
                }
                rel.Digest=strings.ToLower(value)
            }
        case "SHA256SUMS":
            rel.SumsURL=a.BrowserDownloadURL
        }
    }
    if rel.BinaryURL==""||rel.SumsURL==""{
        return verifiedRelease{},errors.New("Preview EXE or SHA256SUMS missing")
    }
    return rel,nil
}
func validatePreviewUpdate(rel verifiedRelease)error{
    if _,e:=parseTrialVersion(rel.Version);e!=nil{return e}
    base:="https://github.com/"+clipCatchReleaseRepo+"/releases/download/"+previewReleasePrefix+rel.Version+"/"
    if rel.BinaryURL!=base+previewAssetName||rel.SumsURL!=base+"SHA256SUMS"{
        return errors.New("Preview V2 전용 배포 파일만 설치할 수 있습니다")
    }
    if rel.Digest!="" && (len(rel.Digest)!=64||!shaRE.MatchString(rel.Digest)){
        return errors.New("Preview SHA-256 검증값이 잘못됐습니다")
    }
    return nil
}
func selectLatestPreview(releases []githubRelease)(verifiedRelease,error){
    var best verifiedRelease
    for _,r:=range releases{
        rel,err:=parsePreviewRelease(r)
        if err!=nil{continue}
        if best.Version==""{best=rel;continue}
        c,err:=compareTrialVersions(rel.Version,best.Version)
        if err==nil&&c>0{best=rel}
    }
    if best.Version==""{return best,errNoPreviewRelease}
    return best,nil
}
func fetchLatestPreviewReleaseContext(ctx context.Context)(verifiedRelease,error){
    req,err:=http.NewRequestWithContext(ctx,http.MethodGet,previewReleaseAPI,nil)
    if err!=nil{return verifiedRelease{},err}
    req.Header.Set("Accept","application/vnd.github+json")
    req.Header.Set("User-Agent","ClipCatch-Preview-V2/"+appVersion)
    client:=&http.Client{Timeout:15*time.Second}
    resp,err:=client.Do(req)
    if err!=nil{return verifiedRelease{},err}
    defer resp.Body.Close()
    if resp.StatusCode!=200{return verifiedRelease{},updateHTTPError(resp,"Preview GitHub releases",time.Now())}
    b,err:=io.ReadAll(io.LimitReader(resp.Body,(2<<20)+1))
    if err!=nil{return verifiedRelease{},err}
    if len(b)>2<<20{return verifiedRelease{},errors.New("Preview release metadata exceeds limit")}
    var releases []githubRelease
    if err=json.Unmarshal(b,&releases);err!=nil{return verifiedRelease{},fmt.Errorf("Preview release metadata: %w",err)}
    return selectLatestPreview(releases)
}
