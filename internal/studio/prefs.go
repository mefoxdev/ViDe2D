package studio

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/mefoxdev/vide-formats/project"
)

// studioPrefs are the viewport toggles that outlive a session.
type studioPrefs struct {
	ShowCollisions bool `json:"show_collisions"`
}

func studioPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vide-studio", "studio.json")
}

// loadStudioPrefs reads the settings; a missing or broken file means defaults.
func loadStudioPrefs(path string) studioPrefs {
	var p studioPrefs
	if path == "" {
		return p
	}
	f, err := os.Open(path)
	if err != nil {
		return studioPrefs{}
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097)) // never read more than a little
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &p) != nil {
		return studioPrefs{}
	}
	return p
}

func saveStudioPrefsTo(path string, p studioPrefs) error {
	if path == "" {
		return os.ErrNotExist
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return project.Save(path, data)
}

func (s *Studio) saveStudioPrefs() {
	if s.ui == nil { // tests without a window do not touch the user's settings
		return
	}
	if err := saveStudioPrefsTo(studioPrefsPath(), s.prefs); err != nil {
		s.Logf("Settings not saved: %v", err)
	}
}
