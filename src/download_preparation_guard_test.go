package main

import (
    "context"
    "testing"
    "time"
)

func waitForGuardTimeout(t *testing.T,ctx context.Context, expected string,g *downloadPreparationGuard){
    t.Helper()
    select {
    case <-ctx.Done():
    case <-time.After(2*time.Second):
        t.Fatal("guard did not end stalled metadata stage")
    }
    g.stop()
    if got:=g.errorMessage();got!=expected{
        t.Fatalf("expected %q, got %q",expected,got)
    }
}
func TestDownloadMetadataPhaseTimeoutIsRetryable(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    defer cancel()
    g:=newDownloadPreparationGuard(ctx,cancel,80*time.Millisecond,160*time.Millisecond)
    g.observe("[youtube] Downloading webpage") // not trusted as metadata
    waitForGuardTimeout(t,ctx,"CC-110-METADATA-STALLED",g)
    code,_,advice:=classifyDownloadError(g.errorMessage(),"youtube.com")
    if code!="CC-110"||advice=="" {t.Fatal("Metadata timeout not shown as an actionable error")}
}
func TestDownloadPreparationStallAfterTitleReturnsVisibleError(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    defer cancel()
    g:=newDownloadPreparationGuard(ctx,cancel,160*time.Millisecond,80*time.Millisecond)
    g.observe("CLIP_TITLE_JSON|\"test clip\"")
    waitForGuardTimeout(t,ctx,"CC-111-DOWNLOAD-PREPARATION-STALLED",g)
    code,_,advice:=classifyDownloadError(g.errorMessage(),"youtube.com")
    if code!="CC-111"||advice=="" {t.Fatal("Preparation stall not classified")}
}
func TestDownloadGuardStopsAfterFirstMediaProgress(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    defer cancel()
    g:=newDownloadPreparationGuard(ctx,cancel,100*time.Millisecond,100*time.Millisecond)
    g.observe("CLIP_TITLE_JSON|\"long movie\"")
    g.observe("CLIP_PROGRESS|1.0%|1MiB/s|10:00")
    // Allow enough time for both timeout phases to elapse. Transfers have
    // their own network/socket retries; elapsed runtime must not stop them.
    time.Sleep(240*time.Millisecond)
    if ctx.Err()!=nil||g.errorMessage()!="" {t.Fatal("Normal video transfer was prematurely killed")}
    g.stop()
}
func TestDownloadGuardStopsCleanlyWhenJobIsCancelled(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    g:=newDownloadPreparationGuard(ctx,cancel,100*time.Millisecond,100*time.Millisecond)
    cancel()
    g.stop()
    if g.errorMessage()!="" {t.Fatal("Explicit cancellation mislabeled as metadata timeout")}
}


func TestDownloadGuardRecognizesFFmpegDestinationWithoutProgressTemplate(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    defer cancel()
    g:=newDownloadPreparationGuard(ctx,cancel,100*time.Millisecond,100*time.Millisecond)
    g.observe("CLIP_TITLE_JSON|\\\"long clip\\\"")
    g.observe("[download] Destination: local-clip.mp4")
    time.Sleep(240*time.Millisecond)
    if ctx.Err()!=nil||g.errorMessage()!="" {
        t.Fatal("FFmpeg external download without progress template was wrongly killed")
    }
    g.stop()
}
