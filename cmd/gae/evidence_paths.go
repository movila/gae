package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/movila/gae/internal/evidence"
	"github.com/movila/gae/internal/workspace"
)

func findExportLogs(ws workspace.Workspace, session string) (files []string, exportRoot string, err error) {
	// A caller in a legacy log directory can still export that chain. Keep
	// its relative destination separate from the root's current sessions.
	if ws.Directory != ws.Root {
		files, err = sessionLogs(ws.Directory, session)
		if err != nil || len(files) != 0 {
			return files, ws.Directory, err
		}
	}

	files, err = sessionLogs(ws.Root, session)
	if err != nil {
		return nil, "", err
	}
	if len(files) == 0 {
		return nil, "", fmt.Errorf("no matching session logs in %s", filepath.Join(ws.Root, ".gae", "sessions"))
	}
	return files, ws.Root, nil
}

func sessionLogs(root, session string) ([]string, error) {
	dir := filepath.Join(root, ".gae", "sessions")
	if session != "" {
		path := evidence.SessionFile(dir, session)
		_, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var logs []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".jsonl") {
			logs = append(logs, filepath.Join(dir, entry.Name()))
		}
	}
	return logs, nil
}
