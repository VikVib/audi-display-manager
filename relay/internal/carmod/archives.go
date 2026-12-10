package carmod

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const Vehicle = "vehicles/audie5/"

type Archive struct {
	Path       string
	Updated    time.Time
	Integrated bool
}

func Directories() []string {
	home, _ := os.UserHomeDir()
	user := os.Getenv("BEAMNG_USERFOLDER")
	var candidates []string
	if user != "" {
		candidates = append(candidates, filepath.Join(user, "mods"))
	}
	if runtime.GOOS == "windows" {
		if cfg, err := os.ReadFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "BeamNG", "BeamNG.drive.ini")); err == nil {
			for _, line := range strings.Split(string(cfg), "\n") {
				key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
				if ok && strings.EqualFold(strings.TrimSpace(key), "userFolder") {
					path := strings.Trim(strings.TrimSpace(value), "\"")
					if filepath.IsAbs(path) {
						candidates = append(candidates, filepath.Join(path, "mods"))
					}
				}
			}
		}
		candidates = append(candidates, filepath.Join(os.Getenv("LOCALAPPDATA"), "BeamNG", "BeamNG.drive", "current", "mods"), filepath.Join(home, "Documents", "BeamNG.drive", "mods"))
	} else {
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		candidates = append(candidates,
			filepath.Join(data, "BeamNG", "BeamNG.drive", "current", "mods"),
			filepath.Join(data, "BeamNG.drive", "current", "mods"),
			filepath.Join(home, ".local", "share", "Steam", "steamapps", "compatdata", "284160", "pfx", "drive_c", "users", "steamuser", "AppData", "Local", "BeamNG", "BeamNG.drive", "current", "mods"),
		)
	}
	return candidates
}

func Find(dirs []string) []Archive {
	var found []Archive
	seen := map[string]bool{}
	for _, dir := range dirs {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		resolved, err = filepath.Abs(resolved)
		if err != nil {
			continue
		}
		key := resolved
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		entries, err := os.ReadDir(resolved)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !strings.EqualFold(filepath.Ext(entry.Name()), ".zip") {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			path := filepath.Join(resolved, entry.Name())
			valid, integrated := inspect(path)
			if valid {
				found = append(found, Archive{path, info.ModTime(), integrated})
			}
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].Integrated != found[j].Integrated {
			return found[i].Integrated
		}
		if found[i].Updated.Equal(found[j].Updated) {
			return found[i].Path < found[j].Path
		}
		return found[i].Updated.After(found[j].Updated)
	})
	return found
}

func inspect(path string) (bool, bool) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return false, false
	}
	defer archive.Close()
	_, info := fs.Stat(&archive.Reader, Vehicle+"info.json")
	_, cockpit := fs.Stat(&archive.Reader, Vehicle+"cockpit/main.html")
	_, integration := fs.Stat(&archive.Reader, Vehicle+"cockpit/media-relay.js")
	return info == nil && cockpit == nil, integration == nil
}
