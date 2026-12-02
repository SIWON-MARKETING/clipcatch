package main

import (
    "errors"
    "os"
    "path/filepath"
    "strings"
)

// Segment-only source files are downloaded under the app data directory.
// They are not user output and may be deleted only with a matching job receipt.
func (a *App) isSegmentWorkspace(j *Job) bool {
    if j == nil || j.Task != "segment" || j.Segment == nil || j.DownloadDir == "" {
        return false
    }
    root, err := filepath.Abs(filepath.Join(a.dataDir, "segment-work"))
    if err != nil { return false }
    dir, err := filepath.Abs(j.DownloadDir)
    if err != nil || filepath.Dir(dir) != root { return false }
    st, err := os.Lstat(dir)
    if err != nil || !st.IsDir() || st.Mode() & os.ModeSymlink != 0 { return false }
    actualRoot, err := filepath.EvalSymlinks(root)
    if err != nil { return false }
    actualDir, err := filepath.EvalSymlinks(dir)
    if err != nil || filepath.Dir(actualDir) != actualRoot { return false }
    receipt, err := os.ReadFile(filepath.Join(dir, ".clipcatch-segment-job"))
    return err == nil && string(receipt) == j.ID
}

func (a *App) prepareSegmentWorkspace(j *Job) error {
    if j == nil || j.Segment == nil || j.Task != "segment" {
        return nil
    }
    if j.DownloadDir != "" {
        if a.isSegmentWorkspace(j) { return nil }
        return errors.New("invalid segment temporary directory")
    }
    root := filepath.Join(a.dataDir, "segment-work")
    if err := os.MkdirAll(root, 0700); err != nil { return err }
    dir, err := os.MkdirTemp(root, "job-")
    if err != nil { return err }
    if err := os.WriteFile(filepath.Join(dir, ".clipcatch-segment-job"), []byte(j.ID), 0600); err != nil {
        _ = os.RemoveAll(dir)
        return err
    }
    j.DownloadDir = dir
    a.mutateJob(j.ID, func(st *Job) { st.DownloadDir = dir })
    return nil
}

func (a *App) cleanupSegmentWorkspace(j *Job) error {
    if !a.isSegmentWorkspace(j) { return errors.New("segment directory ownership not verified") }
    if j.BridgeKey != "" {
        dir, err := filepath.Abs(j.DownloadDir)
        if err != nil { return err }
        actualDir, err := filepath.EvalSymlinks(dir)
        if err != nil { return err }
        if a.segmentContainsSavedFiles(dir, actualDir) {
            return errors.New("bridge workspace contains the configured save directory")
        }
    }
    if err := os.RemoveAll(j.DownloadDir); err != nil { return err }
    clear := func(st *Job) {
        st.DownloadDir = ""
        st.OriginalFile = ""
        st.Media = nil
    }
    if j.BridgeKey == "" {
        a.mutateJob(j.ID, clear)
        return nil
    }
    a.mu.Lock()
    defer a.mu.Unlock()
    for _, st := range a.state.Jobs {
        if st.ID != j.ID || st.DownloadDir != j.DownloadDir {
            continue
        }
        clear(st)
        if st.Status != "done" {
            st.File = ""
        }
        break
    }
    return nil
}

func (a *App) segmentContainsSavedFiles(dir, actualDir string) bool {
	save, err := filepath.Abs(a.saveDir)
	if err != nil {
		return true
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	inside := func(dir, save string) bool {
		rel, err := filepath.Rel(dir, save)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if inside(absolute, save) {
		return true
	}
	actualSave, err := filepath.EvalSymlinks(save)
	return err == nil && inside(actualDir, actualSave)
}
