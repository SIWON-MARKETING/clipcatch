package main

// Conservative fast path for an already accurately cut, compatible section.
// Never use stream copy to seek within a full source. It can start at the
// preceding keyframe instead of the requested frame.
import (
    "math"
    "strconv"
    "strings"
)

func segmentCopyVideoEligible(info editMedia, source string, full bool, hasAudio bool) bool {
    if full || !hasAudio || !editIsMP4(info, source) { return false }
    p, err := planEdit(info)
    if err != nil || !p.CopyVideo || p.Rotated || len(p.Audio) != 1 { return false }
    v := p.Video
    videos := 0
    for _, stream := range info.Streams {
        if stream.Type == "video" { videos++ }
    }
    // Only an unambiguous, ordinary progressive 8-bit H.264 MP4 at the
    // existing output rate is eligible. Unknown or atypical metadata falls
    // back to the already tested libx264 conversion.
    if videos != 1 || v.FieldOrder != "progressive" ||
       v.FrameRate != "30/1" || v.Rate != "30/1" ||
       v.SAR != "1:1" || v.Profile == "" ||
       v.Width % 2 != 0 || v.Height % 2 != 0 { return false }
    return true
}

func segmentCopyOutputMatches(before, after editMedia, path string, duration float64) bool {
    if !segmentCopyVideoEligible(after, path, false, true) { return false }
    a, e := planEdit(before)
    if e != nil { return false }
    b, e := planEdit(after)
    if e != nil || len(b.Audio) != 1 { return false }
    audio := b.Audio[0]
    actual, e := strconv.ParseFloat(after.Format.Duration, 64)
    // A failed compatibility or duration check must never publish the fast
    // path. Re-encode instead using the existing accurate conversion.
    return e == nil && isFinite(actual) && math.Abs(actual-duration) <= 0.12 &&
        a.Video.Width == b.Video.Width && a.Video.Height == b.Video.Height &&
        strings.EqualFold(audio.Codec, "aac") && audio.Profile == "LC" &&
        audio.SampleRate == "48000" && audio.Channels == 2
}
