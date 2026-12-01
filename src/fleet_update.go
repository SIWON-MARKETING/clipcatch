package main

// Opt-in enterprise push updates. No update polling, no remote shell and no
// fleet network connection unless an admin configures a managed HTTPS hub.
// A command carries only a pinned official Preview release VERSION; the
// existing SHA-256 and EXE build-identity verification remains mandatory.
import (
    "bufio"
    "context"
    "encoding/json"
    "errors"
    "net/http"
    "net/url"
    "os"
    "path/filepath"
    "runtime"
    "strings"
    "time"
)

type fleetCommand struct {
    ID string
    Channel string
    Version string
    ExpiresAt time.Time
}
func parseFleetCommand(body []byte)(fleetCommand,error){
    var m map[string]any
    if len(body)>4096||json.Unmarshal(body,&m)!=nil{
        return fleetCommand{},errors.New("invalid command JSON")
    }
    get:=func(k string)string{v,_:=m[k].(string);return v}
    c:=fleetCommand{ID:get("request_id"),Channel:get("channel"),Version:get("target_version")}
    c.ExpiresAt,_=time.Parse(time.RFC3339Nano,get("expires_at"))
    if m["execute"]!=true||c.Channel!="preview"||len(c.ID)<10||len(c.ID)>96{
        return fleetCommand{},errors.New("not an approved Preview command")
    }
    for _,r:=range c.ID{
        if !(r>='0'&&r<='9'||r>='a'&&r<='z'||r>='A'&&r<='Z'||r=='-'||r=='_'){
            return fleetCommand{},errors.New("unsafe command ID")
        }
    }
    if _,err:=parseTrialVersion(c.Version);err!=nil{return fleetCommand{},err}
    if time.Now().After(c.ExpiresAt)||c.ExpiresAt.After(time.Now().Add(15*24*time.Hour)){
        return fleetCommand{},errors.New("expired or unbounded command")
    }
    return c,nil
}
func fleetStreamURL(raw string)(string,error){
    u,e:=url.Parse(raw)
    if e!=nil||u.Hostname()==""||u.User!=nil||u.Fragment!=""{
        return "",errors.New("invalid fleet URL")
    }
    if u.Scheme!="https" {
        loopback:=u.Scheme=="http"&&u.Hostname()=="127.0.0.1"
        if !loopback||os.Getenv("CLIPCATCH_FLEET_ALLOW_LOCAL_TEST")!="1"{
            return "",errors.New("fleet hub requires HTTPS")
        }
    }
    if u.Path!="/v1/events"{return "",errors.New("unexpected fleet stream path")}
    u.RawQuery="channel=preview"
    return u.String(),nil
}
func (a *App) watchFleetUpdates(ctx context.Context){
    if !isPreviewBuild(){return}
    raw:=os.Getenv("CLIPCATCH_FLEET_EVENTS_URL")
    token:=os.Getenv("CLIPCATCH_FLEET_AGENT_TOKEN")
    if raw==""||token==""{return} // disabled by default, no PC enrolled
    endpoint,e:=fleetStreamURL(raw)
    if e!=nil{return}
    client:=&http.Client{Transport:&http.Transport{ResponseHeaderTimeout:15*time.Second}}
    delay:=time.Second
    seen:=map[string]bool{}
    for ctx.Err()==nil{
        req,e:=http.NewRequestWithContext(ctx,"GET",endpoint,nil)
        if e!=nil{return}
        req.Header.Set("Authorization","Bearer "+token)
        req.Header.Set("Accept","text/event-stream")
        resp,e:=client.Do(req)
        if e==nil&&resp.StatusCode==200{
            delay=time.Second
            scanner:=bufio.NewScanner(resp.Body)
            scanner.Buffer(make([]byte,4096),8192)
            event,data:="",""
            for scanner.Scan(){
                line:=scanner.Text()
                if strings.HasPrefix(line,"event: "){event=strings.TrimSpace(strings.TrimPrefix(line,"event: "))}
                if strings.HasPrefix(line,"data: "){data=strings.TrimSpace(strings.TrimPrefix(line,"data: "))}
                if line==""{
                    if event=="command"&&data!=""{
                        cmd,err:=parseFleetCommand([]byte(data))
                        if err==nil&&!seen[cmd.ID]&&compareRuntimeVersions(cmd.Version,appVersion)>0{
                            seen[cmd.ID]=true
                            go a.handleFleetCommand(ctx,cmd)
                        }
                    }
                    event,data="",""
                }
            }
            resp.Body.Close()
        }else if resp!=nil{resp.Body.Close()}
        // Reconnect the SSE stream on disconnect: this is not a timer-based
        // GitHub release check. The hub replays the latest command on connect.
        select{case <-ctx.Done():return;case <-time.After(delay):}
        if delay<time.Minute{delay*=2}
    }
}
func (a *App) handleFleetCommand(ctx context.Context,cmd fleetCommand){
    if runtime.GOOS!="windows"||!isPreviewBuild()||cmd.Channel!="preview"||
        compareRuntimeVersions(cmd.Version,appVersion)<=0{return}
    queryCtx,cancel:=context.WithTimeout(ctx,30*time.Second)
    rel,err:=fetchLatestPreviewReleaseContext(queryCtx)
    cancel()
    if err!=nil||rel.Version!=cmd.Version||validatePreviewUpdate(rel)!=nil||
        !releaseCacheValid(rel){return}
    exe,err:=os.Executable()
    if err!=nil{return}
    target:=installedExePath()
    if !strings.EqualFold(filepath.Clean(exe),filepath.Clean(target)){return}
    // Never interrupt active downloads or a local in-progress update.
    // A command is authorized at receipt; only a matching, verified
    // official Preview prerelease may be installed.
    for ctx.Err()==nil&&time.Now().Before(cmd.ExpiresAt){
        a.mu.Lock()
        busy:=a.stopping||updateInProgress(a.state.AppUpdate.Status)||
           a.state.Phase!="ready"||a.premiereSelecting||len(a.activeRuns)>0
        for _,job:=range a.state.Jobs{
            if job.Status=="queued"||job.Status=="downloading"{busy=true;break}
        }
        if !busy{
            a.latestRelease=rel
            a.claimAppUpdateInstallLocked(rel)
            a.mu.Unlock()
            go a.downloadAndInstall(rel,target)
            return
        }
        a.mu.Unlock()
        select{case <-ctx.Done():return;case <-time.After(3*time.Second):}
    }
}
