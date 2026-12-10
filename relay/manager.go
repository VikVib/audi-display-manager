package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed ui/*.html ui/*.css ui/*.js ui/icons/add.png ui/icons/car.png ui/icons/music.png ui/icons/play.png ui/icons/settings.png ui/icons/trash.png
var managerFiles embed.FS

type displayManager struct {
	server       *http.Server
	folder       string
	url          string
	game, guest  string
	stop         func()
	window       *exec.Cmd
	windowClosed chan struct{}
	windowSeen   time.Time
	mu           sync.RWMutex
	track, title string
	revision     string
}

func startManager(ctx context.Context, rendezvous string, sites map[string]*relay, stop func()) (*displayManager, error) {
	folder, err := os.MkdirTemp("", "AudiDisplayManager-")
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		os.Remove(folder)
		return nil, err
	}
	key := make([]byte, 48)
	if _, err = rand.Read(key); err != nil {
		listener.Close()
		os.Remove(folder)
		return nil, err
	}
	origin := "http://" + listener.Addr().String()
	m := &displayManager{folder: folder, url: origin, game: "/" + hex.EncodeToString(key[:24]) + "/", guest: "/" + hex.EncodeToString(key[24:]) + "/", stop: stop}
	ui, err := fs.Sub(managerFiles, "ui")
	if err != nil {
		listener.Close()
		os.Remove(folder)
		return nil, err
	}
	files := http.StripPrefix(strings.TrimSuffix(m.game, "/"), http.FileServer(http.FS(ui)))
	m.server = &http.Server{ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 2 * time.Minute, WriteTimeout: 2 * time.Minute}
	m.server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() {
			http.Error(w, "Invalid host", 400)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch {
		case strings.HasPrefix(r.URL.Path, m.game):
			m.handleManager(w, r, sites, files)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, m.guest):
			m.handleGuest(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	sites["music"] = &relay{provider: "music", musicURL: origin + m.guest + "music.html", ready: make(chan struct{})}
	go func() { _ = m.server.Serve(listener) }()
	if rendezvous != "" {
		err = os.WriteFile(rendezvous, []byte(origin+m.game), 0600)
	}
	if err != nil {
		m.close()
		return nil, err
	}
	go func() { <-ctx.Done(); _ = m.server.Close() }()
	return m, nil
}

func (m *displayManager) close() {

	_ = m.server.Close()
	if m.window != nil {
		_ = m.window.Process.Kill()
		<-m.windowClosed
	}
	_ = os.RemoveAll(m.folder)
}

func (m *displayManager) openBrowserWindow(ctx context.Context, followsGame bool) error {
	browser := findBrowser()
	if browser == "" {
		return fmt.Errorf("Install Edge or Chrome to open the manager")
	}
	window := exec.CommandContext(ctx, browser, "--app="+m.url+m.game,
		"--user-data-dir="+filepath.Join(m.folder, "window"), "--no-first-run",
		"--no-default-browser-check", "--disable-background-mode", "--disable-sync",
		"--no-proxy-server", "--disable-background-timer-throttling", "--window-size=820,680")
	if err := window.Start(); err != nil {
		return err
	}
	m.window = window
	m.windowClosed = make(chan struct{})
	go func() {
		_ = window.Wait()
		close(m.windowClosed)
	}()
	go m.watchBrowserWindow(ctx, followsGame)
	return nil
}

func (m *displayManager) watchBrowserWindow(ctx context.Context, followsGame bool) {
	firstPollDeadline := time.Now().Add(45 * time.Second)
	pulse := time.NewTicker(2 * time.Second)
	defer pulse.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-pulse.C:
			m.mu.RLock()
			last := m.windowSeen
			m.mu.RUnlock()
			if last.IsZero() {
				if now.After(firstPollDeadline) {
					showDesktopError("The desktop window could not connect to Audi Display Manager. Close the window and reopen the preview.")
					m.stop()
					return
				}
				continue
			}
			if !followsGame && now.Sub(last) > 25*time.Second {
				m.stop()
				return
			}
		}
	}
}

func (m *displayManager) handleManager(w http.ResponseWriter, r *http.Request, sites map[string]*relay, files http.Handler) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
	name := strings.TrimPrefix(r.URL.Path, m.game)
	if !strings.HasPrefix(name, "api/") {
		if r.Method != "GET" || (name != "" && name != "manager.html" && name != "manager.js" && name != "manager.css" && !strings.HasPrefix(name, "icons/")) {
			http.NotFound(w, r)
			return
		}
		if name == "" {
			r.URL.Path += "manager.html"
		}
		files.ServeHTTP(w, r)
		return
	}
	if r.Method == "GET" && name == "api/status" {
		m.mu.Lock()
		m.windowSeen = time.Now()
		title := m.title
		m.mu.Unlock()
		active := map[string]bool{}
		for provider, s := range sites {
			s.mu.Lock()
			active[provider] = !s.lastSeen.IsZero() && time.Since(s.lastSeen) < 3*time.Second
			s.mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"active": active, "track": title, "removable": removablePath() != ""})
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != m.url || r.Header.Get("X-Audi-Manager") != "1" {
		http.Error(w, "Manager window only", 403)
		return
	}
	switch name {
	case "api/music":
		if err := m.addTrack(w, r); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
	case "api/clear":
		m.clearTrack()
	case "api/exit":
		w.WriteHeader(http.StatusNoContent)
		_ = http.NewResponseController(w).Flush()
		m.stop()
		return
	case "api/uninstall":
		path := removablePath()
		if path == "" {
			http.Error(w, "This build can be removed from its extracted folder.", http.StatusConflict)
			return
		}
		if err := scheduleRemoval(path); err != nil {
			http.Error(w, "Could not remove the manager executable.", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		_ = http.NewResponseController(w).Flush()
		m.stop()
		return
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func removablePath() string {
	if desktopBuild != "1" {
		return ""
	}
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	switch filepath.Base(path) {
	case "audi-display-manager":
		info, err := os.Lstat(path)
		if err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

func (m *displayManager) addTrack(w http.ResponseWriter, r *http.Request) error {
	decoded, err := url.PathUnescape(r.Header.Get("X-Audi-Track"))
	if err != nil {
		return fmt.Errorf("Invalid track name.")
	}
	return m.saveTrack(decoded, http.MaxBytesReader(w, r.Body, 80*1024*1024))
}

func (m *displayManager) saveTrack(decoded string, input io.Reader) error {
	decoded = filepath.Base(strings.ReplaceAll(decoded, "\\", "/"))
	ext := strings.ToLower(filepath.Ext(decoded))
	switch ext {
	case ".mp3", ".wav", ".ogg", ".flac", ".m4a", ".opus":
	default:
		return fmt.Errorf("Choose an MP3, WAV, FLAC, M4A, Ogg or Opus file.")
	}
	f, err := os.CreateTemp(m.folder, "track-")
	if err != nil {
		return fmt.Errorf("Could not prepare the audio file.")
	}
	defer f.Close()
	defer func() { _ = os.Remove(f.Name()) }()
	bytes, err := io.Copy(f, io.LimitReader(input, 80*1024*1024+1))
	if err != nil || bytes < 16 || bytes > 80*1024*1024 {
		return fmt.Errorf("Could not load the audio file. The limit is 80 MB.")
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("Could not save temporary audio.")
	}
	revision := filepath.Base(f.Name())
	playback := filepath.Join(m.folder, revision+ext)
	if err = os.Rename(f.Name(), playback); err != nil {
		return fmt.Errorf("Could not prepare the audio file.")
	}
	m.mu.Lock()
	old := m.track
	m.track = playback
	m.title = strings.TrimSuffix(decoded, filepath.Ext(decoded))
	m.revision = revision
	m.mu.Unlock()
	if old != "" {
		_ = os.Remove(old)
	}
	return nil
}

func (m *displayManager) clearTrack() {
	m.mu.Lock()
	track := m.track
	m.track, m.title, m.revision = "", "", ""
	m.mu.Unlock()
	if track != "" {
		_ = os.Remove(track)
	}
}

func (m *displayManager) handleGuest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; style-src 'self'")
	name := strings.TrimPrefix(r.URL.Path, m.guest)
	switch name {
	case "music.html", "music.js", "manager.css":
		http.ServeFileFS(w, r, managerFiles, "ui/"+name)
	case "state":
		m.mu.RLock()
		defer m.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"title": m.title, "revision": m.revision})
	case "audio":
		m.mu.RLock()
		defer m.mu.RUnlock()
		if m.track == "" || r.URL.Query().Get("id") != m.revision {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, m.track)
	default:
		http.NotFound(w, r)
	}
}
