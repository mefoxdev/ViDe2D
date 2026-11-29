package studio

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/vide2d/vide-studio/internal/project"
)

func vimgPrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vide-studio", "vimg.json")
}

// loadVimgPrefs reads the Vimg settings; a missing or broken file means the
// defaults.
func loadVimgPrefs(path string) vimgPrefs {
	var p vimgPrefs
	if path == "" {
		return p
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &p) != nil {
		return vimgPrefs{}
	}
	return p
}

func saveVimgPrefsTo(path string, p vimgPrefs) error {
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

func (s *Studio) saveVimgPrefs() {
	if s.ui == nil { // tests without a window do not touch the user's settings
		return
	}
	if err := saveVimgPrefsTo(vimgPrefsPath(), s.vimgPrefs); err != nil {
		s.Logf("Vimg settings not saved: %v", err)
	}
}
