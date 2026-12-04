package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	bridgeV1StatusPath  = "/api/bridge/v1/status"
	bridgeV1JobPath     = "/api/bridge/v1/job"
	bridgeV1ResultPath  = "/api/bridge/v1/result"
	bridgeV1WebOrigin   = "https://owned.siwonai.ai"
	bridgeV1ResultGrace = 90 * time.Second
	bridgeV1SendTimeout = 2 * time.Minute
	bridgeV1PendingMax  = 20
	bridgeV1FontTTL     = 4 * time.Second
)

var bridgeV1OriginRE = regexp.MustCompile(`^https://n-f6a7nwpnid3wtwnp55otlgtgnmq6kwy253hryni-[0-9]{1,2}lu-script\.googleusercontent\.com$`)
var bridgeV1JobIDRE = regexp.MustCompile(`^[0-9]+-[0-9]+$`)

func (a *App) serveBridgeV1(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case bridgeV1StatusPath, bridgeV1JobPath, bridgeV1ResultPath:
	default:
		return false
	}
	if appChannel != "stable" {
		http.NotFound(w, r)
		return true
	}
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || (origins[0] != bridgeV1WebOrigin && !bridgeV1OriginRE.MatchString(origins[0])) {
		writeBridgeV1Error(w, http.StatusForbidden, "FORBIDDEN", "허용된 브릿지 주소에서 다시 시도해 줘.")
		return true
	}
	w.Header().Set("Access-Control-Allow-Origin", origins[0])
	w.Header().Add("Vary", "Origin")
	switch {
	case r.Method == http.MethodOptions:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && r.URL.Path == bridgeV1StatusPath:
		a.bridgeV1Status(w, r)
	case r.Method == http.MethodGet && r.URL.Path == bridgeV1ResultPath:
		a.bridgeV1Result(w, r)
	case r.Method == http.MethodPost && r.URL.Path == bridgeV1JobPath:
		a.bridgeV1Post(w, r)
	default:
		allow := "GET, OPTIONS"
		if r.URL.Path == bridgeV1JobPath {
			allow = "POST, OPTIONS"
		}
		w.Header().Set("Allow", allow)
		writeBridgeV1Error(w, http.StatusMethodNotAllowed, "BAD_REQUEST", "지원하는 요청 방식을 확인해 줘.")
	}
	return true
}

type bridgeV1Error struct {
	Code    string `json:"error_code"`
	Message string `json:"message"`
}

func writeBridgeV1Error(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, bridgeV1Error{Code: code, Message: message})
}

type bridgeV1Acceptance struct {
	ID        string `json:"job_id"`
	Duplicate bool   `json:"duplicate"`
}

type bridgeV1Key struct {
	URL     string
	Start   int
	End     int
	Caption string
}

func (a *App) bridgeV1Post(w http.ResponseWriter, r *http.Request) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeBridgeV1Error(w, http.StatusUnsupportedMediaType, "BAD_CONTENT_TYPE", "JSON 형식으로 작업을 보내 줘.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16000))
	var in *struct {
		URL     *string         `json:"source_url"`
		Start   *int            `json:"start_seconds"`
		End     *int            `json:"end_seconds"`
		Caption json.RawMessage `json:"caption"`
	}
	if err != nil || !utf8.Valid(body) || json.Unmarshal(body, &in) != nil || in == nil {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_REQUEST", "영상 작업 요청을 읽지 못했어.")
		return
	}
	if in.URL == nil {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_URL", "원본 영상 링크를 입력해 줘.")
		return
	}
	clean, host, err := segmentURL(*in.URL)
	if err != nil {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_URL", err.Error())
		return
	}
	if in.Start == nil || in.End == nil || !validSegmentRange(*in.Start, *in.End) {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_RANGE", "시작·종료 시간을 초 단위로 입력해 줘. 한 번에 최대 60분까지 지정할 수 있어.")
		return
	}
	var caption string
	if in.Caption != nil {
		var value *string
		if json.Unmarshal(in.Caption, &value) != nil || value == nil || utf8.RuneCountInString(*value) > 220 {
			writeBridgeV1Error(w, http.StatusBadRequest, "BAD_CAPTION", "본문은 220자 이내의 문자열로 입력해 줘.")
			return
		}
		caption = *value
	}
	spec := segmentSpec{Start: *in.Start, End: *in.End, Kind: "carousel", Caption: caption}
	err = spec.validateRenderOptions(caption == "")
	if err == nil && spec.Caption != "" {
		_, _, _, _, err = segmentBodyLayout(&spec)
	}
	if err != nil {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_CAPTION", err.Error())
		return
	}
	key, _ := json.Marshal(bridgeV1Key{URL: clean, Start: spec.Start, End: spec.End, Caption: caption})
	hash := sha256.Sum256(key)
	status, response := a.enqueueBridgeV1(clean, host, hex.EncodeToString(hash[:]), &spec)
	writeJSON(w, status, response)
}

func (a *App) enqueueBridgeV1(clean, host, key string, spec *segmentSpec) (int, any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	checkedFiles := make(map[string]bool)
	fontChecked, fontAvailable := false, false
	for {
		var checkFile string
		pending := 0
		for _, j := range a.state.Jobs {
			if j.BridgeKey == "" {
				continue
			}
			switch j.Status {
			case "queued", "downloading":
				pending++
				if j.BridgeKey == key {
					return http.StatusAccepted, bridgeV1Acceptance{ID: j.ID, Duplicate: true}
				}
			case "done":
				if j.BridgeKey != key || j.File == "" {
					continue
				}
				exists, checked := checkedFiles[j.File]
				if exists {
					return http.StatusAccepted, bridgeV1Acceptance{ID: j.ID, Duplicate: true}
				}
				if !checked && checkFile == "" {
					checkFile = j.File
				}
			}
		}
		if checkFile != "" {
			// Another request can enqueue while the filesystem responds.
			a.mu.Unlock()
			checkedFiles[checkFile] = nonempty(checkFile)
			a.mu.Lock()
			continue
		}
		if a.newWorkBlockedLocked() {
			message := "업데이트나 종료가 진행 중이야. 잠시 후 다시 시도해 줘."
			if a.updateResumeVersion != "" {
				message = "ClipCatch가 업데이트를 설치하는 중입니다. 1~2분 뒤 다시 눌러 주세요."
			}
			return http.StatusConflict, bridgeV1Error{Code: "BLOCKED", Message: message}
		}
		if a.state.Phase != "ready" {
			return http.StatusConflict, bridgeV1Error{Code: "NOT_READY", Message: "다운로드 도구 준비가 끝난 뒤 다시 시도해 줘."}
		}
		if pending >= bridgeV1PendingMax {
			return http.StatusTooManyRequests, bridgeV1Error{Code: "TOO_MANY", Message: "대기 중이거나 처리 중인 브릿지 작업은 최대 20개야."}
		}
		if spec.Caption == "" || fontAvailable {
			break
		}
		if fontChecked {
			return http.StatusConflict, bridgeV1Error{Code: "FONT_MISSING", Message: "ONE Mobile POP 글꼴을 설치한 뒤 다시 시도해 줘."}
		}
		a.mu.Unlock()
		fontAvailable = a.bridgeFont.available(true)
		fontChecked = true
		a.mu.Lock()
	}
	j := a.newSegmentJobLocked(clean, host, spec)
	j.BridgeKey = key
	select {
	case a.queue <- j.ID:
		// The dispatcher reads the job under this same lock.
		a.addSegmentJobLocked(j)
	default:
		return http.StatusConflict, bridgeV1Error{Code: "BLOCKED", Message: "작업 대기열이 가득 찼어. 잠시 후 다시 시도해 줘."}
	}
	if len(a.workspaceStreams) == 0 && a.workspaceIdleTimer == nil {
		a.armWorkspaceIdleLocked(a.workspaceGrace())
	}
	return http.StatusAccepted, bridgeV1Acceptance{ID: j.ID}
}

type bridgeV1FontCache struct {
	mu        sync.Mutex
	checkedAt time.Time
	found     bool
}

func (c *bridgeV1FontCache) available(refresh bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if refresh || time.Since(c.checkedAt) >= bridgeV1FontTTL {
		_, c.found = installedPopFont()
		c.checkedAt = time.Now()
	}
	return c.found
}

func terminalJobStatus(status string) bool {
	return status == "done" || status == "error" || status == "cancelled"
}

func (j *Job) recordBridgeFinish() {
	if j.BridgeKey != "" && terminalJobStatus(j.Status) {
		j.BridgeFinishedAt = time.Now()
	}
}

func (a *App) bridgeResultGraceRemainingLocked() time.Duration {
	var finished time.Time
	for _, job := range a.state.Jobs {
		if job.BridgeFinishedAt.After(finished) {
			finished = job.BridgeFinishedAt
		}
	}
	return time.Until(finished.Add(bridgeV1ResultGrace))
}

type bridgeV1JobStatus struct {
	ID         string  `json:"job_id"`
	Status     string  `json:"status"`
	Percent    float64 `json:"percent"`
	FileName   string  `json:"file_name"`
	ErrorCode  string  `json:"error_code"`
	ErrorTitle string  `json:"error_title"`
}

var bridgeV1ErrorCode = regexp.MustCompile(`^CC-[0-9]{3}$`)

func (a *App) bridgeV1Status(w http.ResponseWriter, r *http.Request) {
	var ids []string
	if raw := r.URL.Query().Get("ids"); raw != "" {
		ids = strings.SplitN(raw, ",", 51)
	}
	if len(ids) > 50 {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_REQUEST", "한 번에 작업 ID를 50개까지 조회할 수 있어.")
		return
	}
	jobs := make([]bridgeV1JobStatus, 0, len(ids))
	font := a.bridgeFont.available(false)
	a.mu.Lock()
	ready := a.state.Phase == "ready"
	for _, id := range ids {
		result := bridgeV1JobStatus{ID: id, Status: "unknown"}
		for _, j := range a.state.Jobs {
			if j.ID != id || j.BridgeKey == "" {
				continue
			}
			result.Status = j.Status
			if j.Status == "downloading" && j.Stage == "rendering" {
				result.Status = "rendering"
			}
			if isFinite(j.Percent) {
				result.Percent = max(0, min(100, j.Percent))
			}
			switch j.Status {
			case "done":
				base := path.Base(strings.ReplaceAll(j.File, "\\", "/"))
				if base != "." && base != ".." && !strings.ContainsAny(base, "/:") {
					result.FileName = base
				}
			case "error":
				result.ErrorCode, result.ErrorTitle = "CC-199", "영상 작업을 마치지 못했어."
				if bridgeV1ErrorCode.MatchString(j.ErrorCode) {
					result.ErrorCode = j.ErrorCode
					if j.ErrorTitle != "" {
						result.ErrorTitle = j.ErrorTitle
					}
				}
			}
			break
		}
		jobs = append(jobs, result)
	}
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"api": 1, "app": map[string]string{"version": appVersion, "channel": appChannel},
		"ready": ready, "font": font, "jobs": jobs,
	})
}

func (a *App) bridgeV1Result(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	ids := query["id"]
	if err != nil || len(query) != 1 || len(ids) != 1 || !bridgeV1JobIDRE.MatchString(ids[0]) {
		writeBridgeV1Error(w, http.StatusBadRequest, "BAD_REQUEST", "영상 작업 ID를 하나 입력해 줘.")
		return
	}
	job := a.getJob(ids[0])
	if job == nil || job.BridgeKey == "" {
		writeBridgeV1Error(w, http.StatusNotFound, "NOT_FOUND", "영상 작업을 찾지 못했어.")
		return
	}
	if job.Status != "done" {
		writeBridgeV1Error(w, http.StatusConflict, "NOT_READY", "완료된 영상 작업의 MP4만 받을 수 있어.")
		return
	}
	info, err := os.Lstat(job.File)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || !strings.EqualFold(filepath.Ext(job.File), ".mp4") {
		writeBridgeV1Error(w, http.StatusNotFound, "NOT_FOUND", "완료된 MP4 파일을 찾지 못했어.")
		return
	}
	file, err := os.Open(job.File)
	if err != nil {
		writeBridgeV1Error(w, http.StatusNotFound, "NOT_FOUND", "완료된 MP4 파일을 찾지 못했어.")
		return
	}
	defer file.Close()

	a.mu.Lock()
	if a.stopping || updateInProgress(a.state.AppUpdate.Status) {
		a.mu.Unlock()
		writeBridgeV1Error(w, http.StatusConflict, "BLOCKED", "업데이트나 종료가 진행 중이야. 잠시 후 다시 시도해 줘.")
		return
	}
	a.bridgeTransfers++
	a.mu.Unlock()
	sent := false
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.bridgeTransfers--
		if sent {
			a.bridgeResultSentAt = time.Now()
			if !a.stopping && len(a.workspaceStreams) == 0 {
				a.armWorkspaceIdleLocked(bridgeV1ResultGrace)
			}
		}
	}()

	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(bridgeV1SendTimeout)); err != nil {
		writeBridgeV1Error(w, http.StatusInternalServerError, "TRANSFER_FAILED", "결과 영상 전송을 시작하지 못했어.")
		return
	}
	defer controller.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "video/mp4")
	response := &bridgeV1ResultResponse{ResponseWriter: w}
	http.ServeContent(response, r, "", time.Time{}, file)
	// Keep the task active through the last buffered write.
	sent = controller.Flush() == nil && r.Context().Err() == nil &&
		(response.status == http.StatusOK || response.status == http.StatusPartialContent)
}

type bridgeV1ResultResponse struct {
	http.ResponseWriter
	status int
}

func (w *bridgeV1ResultResponse) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
