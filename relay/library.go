package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"audi-display-manager/internal/carmod"
)

const maxTrackBytes = 80 * 1024 * 1024
const maxCoverBytes = 8 * 1024 * 1024

type trackEntry struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Cover  string `json:"cover,omitempty"`
	File   string `json:"file,omitempty"`
	Stock  bool   `json:"stock,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

type musicLibrary struct {
	mu       sync.RWMutex
	root     string
	archive  string
	stock    []trackEntry
	entries  map[string]trackEntry
	selected string
}

type libraryView struct {
	Tracks   []trackEntry `json:"tracks"`
	Selected string       `json:"selected"`
	Mod      string       `json:"mod,omitempty"`
}

func openLibrary(folder string) (*musicLibrary, error) {
	if err := os.MkdirAll(folder, 0700); err != nil {
		return nil, err
	}
	library := &musicLibrary{root: folder, entries: map[string]trackEntry{}}
	data, err := os.ReadFile(filepath.Join(folder, "library.json"))
	if err == nil {
		if err = json.Unmarshal(data, &library.entries); err != nil {
			return nil, fmt.Errorf("read music library: %w", err)
		}
		if library.entries == nil {
			library.entries = map[string]trackEntry{}
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	library.scanMod()
	return library, nil
}

func (l *musicLibrary) scanMod(dirs ...string) {
	if len(dirs) == 0 {
		dirs = carmod.Directories()
	}
	copies := carmod.Find(dirs)
	var path string
	var tracks []trackEntry
	titles := map[string]string{"track-1.wav": "Glass Highway", "track-2.wav": "After the Rain", "track-3.wav": "City at Dawn"}
	for _, candidate := range copies {
		archive, err := zip.OpenReader(candidate.Path)
		if err != nil {
			continue
		}
		for _, file := range archive.File {
			name := strings.TrimPrefix(file.Name, carmod.Vehicle+"cockpit/art/")
			if !strings.HasPrefix(name, "track-") || strings.Contains(name, "/") || !audioName(name) {
				continue
			}
			title := titles[name]
			if title == "" {
				title = strings.TrimSuffix(name, filepath.Ext(name))
			}
			tracks = append(tracks, trackEntry{ID: "stock:" + name, Title: title, File: file.Name, Stock: true})
		}
		_ = archive.Close()
		if len(tracks) > 0 {
			path = candidate.Path
			break
		}
	}
	l.mu.Lock()
	l.archive, l.stock = path, tracks
	l.mu.Unlock()
}

func audioName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".wav", ".ogg", ".flac", ".m4a", ".opus", ".aac":
		return true
	}
	return false
}

func (l *musicLibrary) view() libraryView {
	l.mu.RLock()
	defer l.mu.RUnlock()
	view := libraryView{Tracks: []trackEntry{}, Selected: l.selected}
	if l.archive != "" {
		view.Mod = filepath.Base(l.archive)
	}
	for _, entry := range l.stock {
		if override, ok := l.entries[entry.ID]; ok {
			if override.Hidden {
				continue
			}
			if override.Title != "" {
				entry.Title = override.Title
			}
			entry.Cover = override.Cover
		}
		view.Tracks = append(view.Tracks, entry)
	}
	var imported []trackEntry
	for _, entry := range l.entries {
		if !entry.Stock && !entry.Hidden {
			imported = append(imported, entry)
		}
	}
	sort.Slice(imported, func(i, j int) bool {
		if imported[i].Title != imported[j].Title {
			return imported[i].Title < imported[j].Title
		}
		return imported[i].ID < imported[j].ID
	})
	view.Tracks = append(view.Tracks, imported...)
	for i := range view.Tracks {
		view.Tracks[i].File = ""
	}
	return view
}

func (l *musicLibrary) entryLocked(id string) (trackEntry, bool) {
	entry, ok := l.entries[id]
	if ok && entry.Hidden {
		return trackEntry{}, false
	}
	if ok && !entry.Stock {
		return entry, true
	}
	for _, stock := range l.stock {
		if stock.ID == id {
			if entry.Title != "" {
				stock.Title = entry.Title
			}
			stock.Cover = entry.Cover
			return stock, true
		}
	}
	return trackEntry{}, false
}

func (l *musicLibrary) saveLocked(entry trackEntry) error {
	old, exists := l.entries[entry.ID]
	l.entries[entry.ID] = entry
	if err := l.writeIndexLocked(); err != nil {
		if exists {
			l.entries[entry.ID] = old
		} else {
			delete(l.entries, entry.ID)
		}
		return err
	}
	return nil
}

func (l *musicLibrary) writeIndexLocked() error {
	file, err := os.CreateTemp(l.root, "index-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(l.entries)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), filepath.Join(l.root, "library.json"))
}

func libraryID() (string, error) {
	var value [12]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func (l *musicLibrary) importTrack(name string, input io.Reader) (trackEntry, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if !audioName(name) {
		return trackEntry{}, fmt.Errorf("unsupported audio file")
	}
	id, err := libraryID()
	if err != nil {
		return trackEntry{}, err
	}
	entry := trackEntry{ID: id, Title: strings.TrimSuffix(name, filepath.Ext(name)), File: id + strings.ToLower(filepath.Ext(name))}
	file, err := os.OpenFile(filepath.Join(l.root, entry.File), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return trackEntry{}, err
	}
	count, err := io.Copy(file, io.LimitReader(input, maxTrackBytes+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil || count < 16 || count > maxTrackBytes {
		_ = os.Remove(file.Name())
		return trackEntry{}, fmt.Errorf("audio files must be between 16 bytes and 80 MB")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err = l.saveLocked(entry); err != nil {
		_ = os.Remove(file.Name())
		return trackEntry{}, err
	}
	if l.selected == "" {
		l.selected = id
	}
	return entry, nil
}

func (l *musicLibrary) selectTrack(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id != "" {
		if _, ok := l.entryLocked(id); !ok {
			return fmt.Errorf("track is unavailable")
		}
	}
	l.selected = id
	return nil
}

func (l *musicLibrary) renameTrack(id, title string) error {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 240 {
		return fmt.Errorf("enter a track title")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entryLocked(id)
	if !ok {
		return fmt.Errorf("track is unavailable")
	}
	entry.Title = title
	return l.saveLocked(entry)
}

func (l *musicLibrary) removeTrack(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entryLocked(id)
	if !ok {
		return fmt.Errorf("track is unavailable")
	}
	if entry.Stock {
		entry.Hidden = true
		if err := l.saveLocked(entry); err != nil {
			return err
		}
	} else {
		delete(l.entries, id)
		if err := l.writeIndexLocked(); err != nil {
			l.entries[id] = entry
			return err
		}
		removeLibraryFile(l.root, entry.File)
	}
	removeLibraryFile(l.root, entry.Cover)
	if l.selected == id {
		l.selected = ""
	}
	return nil
}

func removeLibraryFile(root, name string) {
	if name != "" && name == filepath.Base(name) && name != "." && name != ".." {
		_ = os.Remove(filepath.Join(root, name))
	}
}

func (l *musicLibrary) setCover(id string, input io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(input, maxCoverBytes+1))
	if err != nil || len(data) > maxCoverBytes {
		return fmt.Errorf("cover files must be smaller than 8 MB")
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || info.Width > 4096 || info.Height > 4096 {
		return fmt.Errorf("choose a PNG or JPEG up to 4096 × 4096 pixels")
	}
	key, err := libraryID()
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entryLocked(id)
	if !ok {
		return fmt.Errorf("track is unavailable")
	}
	old := entry.Cover
	entry.Cover = key + "." + format
	if err = os.WriteFile(filepath.Join(l.root, entry.Cover), data, 0600); err != nil {
		return err
	}
	if err = l.saveLocked(entry); err != nil {
		removeLibraryFile(l.root, entry.Cover)
		return err
	}
	removeLibraryFile(l.root, old)
	return nil
}

func (l *musicLibrary) serveFile(w http.ResponseWriter, r *http.Request, cover bool) {
	l.mu.RLock()
	entry, ok := l.entryLocked(r.URL.Query().Get("id"))
	archive := l.archive
	l.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	if cover {
		if entry.Cover == "" || entry.Cover != filepath.Base(entry.Cover) {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(l.root, entry.Cover))
		return
	}
	if !entry.Stock {
		if entry.File == "" || entry.File != filepath.Base(entry.File) {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(l.root, entry.File))
		return
	}
	car, err := zip.OpenReader(archive)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer car.Close()
	for _, file := range car.File {
		if file.Name != entry.File || file.UncompressedSize64 > maxTrackBytes {
			continue
		}
		contents, err := file.Open()
		if err != nil {
			break
		}
		data, err := io.ReadAll(io.LimitReader(contents, maxTrackBytes+1))
		_ = contents.Close()
		if err != nil || len(data) > maxTrackBytes {
			break
		}
		http.ServeContent(w, r, filepath.Base(entry.File), time.Time{}, bytes.NewReader(data))
		return
	}
	http.NotFound(w, r)
}
