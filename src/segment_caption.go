package main

import (
	"errors"
	"io/fs"
	"os/exec"
	"strings"
)

// The on-page preview wraps a long caption line, but the renderer used to
// reject it after the download had finished (CC-425). Break such lines before
// queueing. Keep these functions identical to wrapCaption in
// web/inline-download-ui.js; integer units (1/100 em) avoid rounding drift.
func captionUnits(text string) int {
	used := 0
	for _, r := range text {
		switch {
		case r == ' ':
			used += 34
		case r != '\t' && r <= 127:
			used += 55
		default:
			used += 100
		}
	}
	return used
}

// Break at spaces. Only a word that is itself wider than a line is split.
func wrapCaptionLine(line string, limit int) []string {
	out := []string{}
	current, used := "", 0
	flush := func() {
		if current != "" {
			out = append(out, current)
		}
		current, used = "", 0
	}
	for _, word := range strings.Fields(line) {
		if width := captionUnits(word); current != "" && used+34+width <= limit {
			current, used = current+" "+word, used+34+width
			continue
		}
		flush()
		for _, r := range word {
			width := captionUnits(string(r))
			if used+width > limit {
				flush()
			}
			current, used = current+string(r), used+width
		}
	}
	flush()
	return out
}

// Use the fewest lines, then even them out so no single word is left alone.
func balanceCaptionLine(line string, limit int) []string {
	best, longest := wrapCaptionLine(line, limit), 100
	for _, word := range strings.Fields(line) {
		if width := captionUnits(word); width <= limit && width > longest {
			longest = width
		}
	}
	for narrower := limit - 10; narrower >= longest; narrower -= 10 {
		next := wrapCaptionLine(line, narrower)
		if len(next) > len(best) {
			break
		}
		best = next
	}
	return best
}

func wrapSegmentCaption(s *segmentSpec) {
	if s == nil || s.Kind != "carousel" || s.Caption == "" {
		return
	}
	size := 40 // the basic layout shrinks to 40px before a line must break
	if s.Advanced {
		size = s.Size
	}
	out := []string{}
	for _, line := range strings.Split(s.Caption, "\n") {
		if segmentWrapWidth(line, size) <= 1008 {
			out = append(out, line)
			continue
		}
		out = append(out, balanceCaptionLine(line, 100*1008/size-1)...)
	}
	s.Caption = strings.Join(out, "\n")
}

// A short, path-free reason for the job card. Details go to clipcatch.log.
func segmentRenderReason(err error) string {
	var exit *exec.ExitError
	var start *exec.Error
	var file *fs.PathError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &exit), errors.As(err, &start):
		return " 영상 변환 도구가 중간에 멈췄어."
	case errors.As(err, &file), err.Error() == "quality-storage":
		return " 파일을 저장하지 못했어. 디스크 공간과 저장 폴더 권한을 확인해 줘."
	case strings.HasPrefix(err.Error(), "rendered MP4"):
		return " 완성된 영상이 길이·소리 검사를 통과하지 못했어."
	case strings.HasPrefix(err.Error(), "POP font"):
		return " ONE Mobile POP 글꼴을 찾지 못했어."
	}
	return ""
}

func renderOutputTail(output []byte) string {
	text := strings.TrimSpace(string(output))
	if len(text) > 400 {
		text = text[len(text)-400:]
	}
	return strings.ToValidUTF8(text, "")
}
