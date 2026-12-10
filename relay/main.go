// Audi E5 Media Companion. This program only serves frames and fixed controls on loopback.
package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	address         = "127.0.0.1:48158"
	width           = 786
	height          = 326
	browserHome     = "https://duckduckgo.com/"
	bilibiliHome    = "https://www.bilibili.com/"
	youtubeHome     = "https://www.youtube.com/"
	audioChunkBytes = 2048
)

//go:embed media.js
var mediaScript string

var desktopBuild string

func startupError(message string) {
	if desktopBuild == "1" {
		showDesktopError(message)
	}
	log.Fatal(message)
}

type relay struct {
	provider     string
	musicURL     string
	mu           sync.Mutex
	browsers     sync.WaitGroup
	frame        []byte
	audio        []byte
	sequence     uint64
	ready        chan struct{}
	session      *session
	problem      string
	editSequence uint64
	editing      bool
	attempt      int
	lastSeen     time.Time
}

type session struct {
	cancel  context.CancelFunc
	ctx     context.Context
	attempt int
}

type touch struct {
	Type  string  `json:"type"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Delta float64 `json:"delta"`
	Query string  `json:"query"`
}

func findBrowser() string {
	found := findBrowsers()
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

func findBrowsers() []string {
	var found []string
	add := func(path string) {
		for _, existing := range found {
			if strings.EqualFold(existing, path) {
				return
			}
		}
		found = append(found, path)
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"Google/Chrome/Application/chrome.exe", "Microsoft/Edge/Application/msedge.exe"} {
			for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("PROGRAMFILES"), os.Getenv("LOCALAPPDATA")} {
				if root == "" {
					continue
				}
				path := filepath.Join(root, name)
				if info, err := os.Stat(path); err == nil && !info.IsDir() {
					add(path)
				}
			}
		}
	}
	for _, name := range []string{"chromium", "google-chrome", "google-chrome-stable", "microsoft-edge", "microsoft-edge-stable", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			add(path)
		}
	}
	return found
}

var steamLibraryPath = regexp.MustCompile(`(?m)^\s*"path"\s+"([^"\r\n]+)"`)

func findBeamNG() string {
	var roots []string
	if runtime.GOOS == "windows" {
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			config := filepath.Join(dir, "BeamNG", "BeamNG.drive.ini")
			if data, err := os.ReadFile(config); err == nil {
				for _, line := range strings.Split(string(data), "\n") {
					key, value, ok := strings.Cut(line, "=")
					if ok && strings.TrimSpace(key) == "installPath" {
						game := filepath.Join(strings.TrimSpace(value), "BeamNG.drive.exe")
						if info, err := os.Stat(game); err == nil && !info.IsDir() {
							return game
						}
					}
				}
			}
		}
		for _, name := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			if dir := os.Getenv(name); dir != "" {
				roots = append(roots, filepath.Join(dir, "Steam"))
			}
		}
	} else if dir, err := os.UserHomeDir(); err == nil {
		roots = []string{
			filepath.Join(dir, ".steam", "steam"),
			filepath.Join(dir, ".local", "share", "Steam"),
			filepath.Join(dir, ".var", "app", "com.valvesoftware.Steam", "data", "Steam"),
		}
	}
	libraries := append([]string(nil), roots...)
	for _, root := range roots {
		data, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, row := range steamLibraryPath.FindAllStringSubmatch(string(data), -1) {
			libraries = append(libraries, strings.ReplaceAll(row[1], "\\\\", "\\"))
		}
	}
	name := "BeamNG.drive.exe"
	if runtime.GOOS == "linux" {
		name = filepath.Join("BinLinux", "BeamNG.drive.x64")
	}
	for _, library := range libraries {
		path := filepath.Join(library, "steamapps", "common", "BeamNG.drive", name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func allowedSiteDocument(provider, raw string) bool {
	if provider == "browser" {
		return publicWebURL(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	if provider == "bilibili" {
		switch u.Hostname() {
		case "www.bilibili.com", "m.bilibili.com", "search.bilibili.com", "player.bilibili.com":
			path := strings.ToLower(u.Path)
			return !strings.Contains(path, "login") && !strings.Contains(path, "signin")
		}
		return false
	}
	if provider == "youtube" {
		switch u.Hostname() {
		case "www.youtube.com", "m.youtube.com", "consent.youtube.com":
			path := strings.ToLower(u.Path)
			return !strings.Contains(path, "login") && !strings.Contains(path, "signin")
		}
	}
	return false
}

func publicWebURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	dot := strings.LastIndexByte(host, '.')
	if dot <= 0 || len(host)-dot < 3 || net.ParseIP(host) != nil {
		return false
	}
	suffix := host[dot+1:]
	if !strings.HasPrefix(suffix, "xn--") && strings.IndexFunc(suffix, func(c rune) bool { return c < 'a' || c > 'z' }) >= 0 {
		return false
	}
	for _, ending := range []string{".local", ".localhost", ".internal", ".lan", ".home", ".arpa", ".test", ".invalid"} {
		if strings.HasSuffix(host, ending) {
			return false
		}
	}
	return true
}

func browserDestination(query string) string {
	if strings.Contains(query, "://") {
		if publicWebURL(query) {
			return query
		}
		return ""
	}
	if !strings.ContainsAny(query, " \t") {
		address := "https://" + query
		if publicWebURL(address) {
			return address
		}
	}
	return browserHome + "?q=" + url.QueryEscape(query)
}

func pageNavigation(target string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		_, _, reason, _, err := page.Navigate(target).Do(ctx)
		if err == nil && reason != "" {
			return errors.New(reason)
		}
		return err
	})
}

func (r *relay) notify() {
	close(r.ready)
	r.ready = make(chan struct{})
}

func (r *relay) start(parent context.Context) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastSeen = time.Now()
	if parent.Err() != nil || r.session != nil || r.problem != "" {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	s := &session{cancel: cancel, attempt: r.attempt}
	r.session = s
	r.browsers.Add(1)
	go func() {
		defer r.browsers.Done()
		r.runBrowser(ctx, s)
	}()
}

func (r *relay) runBrowser(parent context.Context, s *session) {
	defer s.cancel()
	browsers := findBrowsers()
	if len(browsers) == 0 {
		r.fail(s, "Install Edge, Chrome, or Chromium to use the Media Companion.")
		return
	}
	profile, err := os.MkdirTemp("", "audie5-media-")
	if err != nil {
		r.fail(s, "Could not create an isolated guest browser.")
		return
	}
	defer os.RemoveAll(profile)
	alloc, stop := chromedp.NewExecAllocator(parent,
		chromedp.ExecPath(browsers[s.attempt%len(browsers)]), chromedp.UserDataDir(profile),
		chromedp.Flag("headless", "new"), chromedp.Flag("incognito", true),
		chromedp.Flag("no-first-run", true), chromedp.Flag("no-default-browser-check", true),
		chromedp.Flag("disable-sync", true), chromedp.Flag("disable-background-mode", true),
		chromedp.Flag("disable-gpu", true), chromedp.Flag("disable-accelerated-video-decode", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("no-sandbox", false),
		chromedp.Flag("remote-debugging-address", "127.0.0.1"))
	defer stop()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()

	frames := make(chan *page.EventScreencastFrame, 1)
	chromedp.ListenTarget(ctx, func(event any) {
		switch e := event.(type) {
		case *page.EventScreencastFrame:
			// Acknowledge every frame, including frames skipped while the display is busy.
			go func() { _ = chromedp.Run(ctx, page.ScreencastFrameAck(e.SessionID)) }()
			select {
			case <-frames:
			default:
			}
			frames <- e
		case *fetch.EventRequestPaused:
			go func() {
				target := chromedp.FromContext(ctx).Target
				executor := cdp.WithExecutor(ctx, target)
				if e.Request.URL == r.musicURL || allowedSiteDocument(r.provider, e.Request.URL) {
					_ = fetch.ContinueRequest(e.RequestID).Do(executor)
				} else {
					_ = fetch.FailRequest(e.RequestID, network.ErrorReasonBlockedByClient).Do(executor)
				}
			}()
		case *cdpruntime.EventBindingCalled:
			if e.Name == "audie5TextFocus" && r.provider != "music" && (e.Payload == "0" || e.Payload == "1") {
				r.mu.Lock()
				focused := e.Payload == "1"
				if r.session == s && (focused || r.editing != focused) {
					r.editing = focused
					r.editSequence++
					r.notify()
				}
				r.mu.Unlock()
				break
			}
			if e.Name != "audie5VideoAudio" || len(e.Payload) != base64.StdEncoding.EncodedLen(audioChunkBytes) {
				break
			}
			block, err := base64.StdEncoding.DecodeString(e.Payload)
			if err == nil && len(block) == audioChunkBytes {
				r.mu.Lock()
				if r.session == s {
					r.audio = append(r.audio, block...)
					if len(r.audio) > 4*audioChunkBytes {
						r.audio = r.audio[audioChunkBytes:]
					}
					r.notify()
				}
				r.mu.Unlock()
			}
		}
	})
	fail := time.AfterFunc(28*time.Second, cancel)
	err = chromedp.Run(ctx,
		emulation.SetDeviceMetricsOverride(width, height, .8, false),
		cdpruntime.Enable(),
		cdpruntime.AddBinding("audie5VideoAudio"),
		cdpruntime.AddBinding("audie5TextFocus"),
		fetch.Enable().WithPatterns([]*fetch.RequestPattern{{ResourceType: network.ResourceTypeDocument}}),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := page.AddScriptToEvaluateOnNewDocument(mediaScript + `
			addEventListener("click", event => {
			    const link = event.target.closest?.("a[target]");
			    if (link) link.target = "_self";
			}, true);`).Do(ctx)
			return err
		}),
		page.StartScreencast().WithFormat(page.ScreencastFormatJpeg).WithQuality(55).
			WithMaxWidth(630).WithMaxHeight(262).WithEveryNthFrame(1))
	fail.Stop()
	if err != nil {
		r.fail(s, "Could not start the browser. Retry from Display Manager.")
		log.Printf("%s browser startup: %v", r.provider, err)
		return
	}
	target := browserHome
	if r.provider == "bilibili" {
		target = bilibiliHome
	}
	if r.provider == "youtube" {
		target = youtubeHome
	}
	if r.provider == "music" {
		target = r.musicURL
	}
	navigation, stopNavigation := context.WithTimeout(ctx, 25*time.Second)
	err = chromedp.Run(navigation, chromedp.ActionFunc(func(ctx context.Context) error {
		_, _, reason, _, err := page.Navigate(target).Do(ctx)
		if err == nil && reason != "" {
			return errors.New(reason)
		}
		return err
	}))
	stopNavigation()
	if err != nil {
		r.fail(s, "Could not load the page. Check your connection and retry.")
		log.Printf("%s navigation: %v", r.provider, err)
		return
	}
	r.mu.Lock()
	if r.session == s {
		s.ctx = ctx
	}
	r.mu.Unlock()

	var lastFrame time.Time
	for {
		select {
		case <-ctx.Done():
			r.fail(s, "The browser disconnected. Restart the companion to try again.")
			return
		case event := <-frames:
			if time.Since(lastFrame) < 33*time.Millisecond {
				continue
			}
			frame, err := base64.StdEncoding.DecodeString(event.Data)
			if err != nil || len(frame) > 125000 {
				continue
			}
			r.mu.Lock()
			if r.session == s {
				r.frame = frame
				r.sequence++
				lastFrame = time.Now()
				r.notify()
			}
			r.mu.Unlock()
		}
	}
}

func (r *relay) fail(s *session, problem string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.session == s {
		r.frame, r.audio, r.session, r.problem = nil, nil, nil, problem
		r.notify()
	}
}

func (r *relay) closeBrowser() {
	if r.session != nil {
		r.session.cancel()
	}
	r.session, r.frame, r.audio, r.problem = nil, nil, nil, ""
	r.editSequence++
	r.editing = false
	r.notify()
}

func (r *relay) idle() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.session != nil && time.Since(r.lastSeen) > 3*time.Second {
		r.closeBrowser()
	}
}

func (r *relay) serveFrame(ctx context.Context, w http.ResponseWriter, req *http.Request) {
	r.start(ctx)
	since, _ := strconv.ParseUint(req.Header.Get("X-Audi-Frame"), 10, 64)
	editSince, _ := strconv.ParseUint(req.Header.Get("X-Audi-Edit"), 10, 64)
	deadline := time.NewTimer(250 * time.Millisecond)
	defer deadline.Stop()
	for {
		r.mu.Lock()
		frame, sequence, problem, ready := r.frame, r.sequence, r.problem, r.ready
		editSeq, editing := r.editSequence, r.editing
		audio := r.audio
		r.audio = nil
		r.mu.Unlock()
		if problem != "" {
			http.Error(w, problem, http.StatusServiceUnavailable)
			return
		}
		if len(audio) > 0 {
			w.Header().Set("X-Audi-Audio", base64.StdEncoding.EncodeToString(audio))
		}
		if editSeq != editSince {
			w.Header().Set("X-Audi-Edit", strconv.FormatUint(editSeq, 10)+","+strconv.FormatBool(editing))
		}
		if len(frame) > 0 && sequence != since {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Content-Length", strconv.Itoa(len(frame)))
			w.Header().Set("X-Audi-Frame", strconv.FormatUint(sequence, 10))
			_, _ = w.Write(frame)
			return
		}
		if len(audio) > 0 || editSeq != editSince {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-req.Context().Done():
			return
		case <-ready:
		case <-deadline.C:
			if len(frame) == 0 {
				http.Error(w, "Starting the guest browser…", http.StatusServiceUnavailable)
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
	}
}

func (r *relay) serveInput(w http.ResponseWriter, req *http.Request) {
	var t touch
	if json.NewDecoder(http.MaxBytesReader(w, req.Body, 512)).Decode(&t) != nil {
		http.Error(w, "Invalid input.", http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	var browser context.Context
	if r.session != nil {
		browser = r.session.ctx
	}
	r.mu.Unlock()
	if browser == nil {
		http.Error(w, "Browser is starting.", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(browser, 2*time.Second)
	defer cancel()
	var err error
	switch t.Type {
	case "type", "backspace", "enter":
		text := t.Query
		if r.provider == "music" || (t.Type == "type" && (text == "" || len(text) > 256)) {
			http.Error(w, "Invalid text input.", http.StatusBadRequest)
			return
		}
		var editable bool
		err = chromedp.Run(ctx, chromedp.Evaluate(`(() => {
			const field = document.activeElement;
			return Boolean(field && !field.readOnly && !field.disabled && (field.isContentEditable || field.matches("textarea,input:not([type]),input[type=text],input[type=search],input[type=url]")));
		})()`, &editable))
		if err == nil && editable {
			switch t.Type {
			case "type":
				err = chromedp.Run(ctx, input.InsertText(text))
			case "backspace":
				err = chromedp.Run(ctx, chromedp.KeyEvent(kb.Backspace))
			case "enter":
				err = chromedp.Run(ctx, chromedp.KeyEvent(kb.Enter))
			}
		}
	case "back", "reload", "home":
		if r.provider != "browser" {
			http.Error(w, "Browser navigation is unavailable on this page.", http.StatusBadRequest)
			return
		}
		switch t.Type {
		case "back":
			err = chromedp.Run(ctx, chromedp.NavigateBack())
		case "reload":
			err = chromedp.Run(ctx, page.Reload())
		case "home":
			err = chromedp.Run(ctx, pageNavigation(browserHome))
		}
	case "search":
		if r.provider == "music" {
			http.Error(w, "Search is available in the video apps.", http.StatusBadRequest)
			return
		}
		query := strings.TrimSpace(t.Query)
		if query == "" || len(query) > 256 {
			http.Error(w, "Invalid search.", http.StatusBadRequest)
			return
		}
		target := browserDestination(query)
		if r.provider == "bilibili" {
			target = "https://search.bilibili.com/all?keyword=" + url.QueryEscape(query)
		}
		if r.provider == "youtube" {
			target = "https://www.youtube.com/results?search_query=" + url.QueryEscape(query)
		}
		if target == "" {
			http.Error(w, "Enter a public HTTPS address.", http.StatusBadRequest)
			return
		}
		err = chromedp.Run(ctx, pageNavigation(target))
	case "click", "scroll":
		if t.X < 0 || t.X >= width || t.Y < 0 || t.Y >= height || t.Delta < -600 || t.Delta > 600 {
			http.Error(w, "Invalid pointer position.", http.StatusBadRequest)
			return
		}
		if t.Type == "click" {
			err = chromedp.Run(ctx, chromedp.MouseClickXY(t.X, t.Y))
		} else {
			err = chromedp.Run(ctx, input.DispatchMouseEvent(input.MouseWheel, t.X, t.Y).WithDeltaY(t.Delta))
		}
	default:
		http.Error(w, "Unrecognized input.", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "The browser could not accept this action.", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	beamng := flag.String("beamng", "", "Optionally launch your installed BeamNG game alongside this helper")
	launch := flag.Bool("launch", false, "Find an installed copy of BeamNG and start it")
	steam := flag.Bool("steam", false, "Start the BeamNG executable passed in by Steam")
	watch := flag.Bool("watch-beamng", false, "Open Display Manager when BeamNG starts")
	follow := flag.Uint("follow-beamng", 0, "Close Display Manager when this BeamNG process exits")
	quiet := flag.Bool("quiet-if-running", false, "Skip opening another Display Manager window")
	uninstall := flag.Bool("uninstall", false, "Remove the installed desktop application")
	manager := flag.String("manager", "", "Write the manager window URL to the launcher rendezvous file")
	flag.Parse()
	if *watch {
		if err := watchBeamNG(); err != nil {
			log.Print(err)
		}
		return
	}
	if *uninstall {
		if err := uninstallDesktop(); err != nil {
			startupError(err.Error())
		}
		return
	}
	gameArgs := flag.Args()
	if *steam {
		if len(gameArgs) == 0 {
			startupError("Steam did not pass the BeamNG executable.")
		}
		switch strings.ToLower(filepath.Base(gameArgs[0])) {
		case "beamng.drive.exe", "beamng.drive.x64.exe", "beamng.drive.x64":
			*beamng, gameArgs = gameArgs[0], gameArgs[1:]
		default:
			startupError("The Steam launch command must point to a BeamNG executable.")
		}
	}
	if *launch && *beamng == "" {
		*beamng = findBeamNG()
		if *beamng == "" {
			startupError("BeamNG was not found in Steam's libraries. Use --beamng with the path to the game.")
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *follow != 0 {
		if *follow > uint(^uint32(0)) || followBeamNG(ctx, uint32(*follow), stop) != nil {
			return
		}
	}
	sites := map[string]*relay{
		"browser":  {provider: "browser", ready: make(chan struct{})},
		"youtube":  {provider: "youtube", ready: make(chan struct{})},
		"bilibili": {provider: "bilibili", ready: make(chan struct{})},
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		if *quiet || *follow != 0 {
			conn, dialErr := net.DialTimeout("tcp4", address, 150*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				return
			}
		}
		startupError(fmt.Sprintf("Could not listen on %s. Close any older Audi E5 helper first. %v", address, err))
	}
	var desktop *displayManager
	if *manager != "" || desktopBuild == "1" {
		audi, err := startManager(ctx, *manager, sites, stop)
		if err != nil {
			_ = listener.Close()
			startupError(err.Error())
		}
		defer audi.close()
		if *manager == "" {
			if nativeWindowSupported {
				desktop = audi
			} else if err = audi.openBrowserWindow(ctx, *beamng != ""); err != nil {
				_ = listener.Close()
				audi.close()
				startupError(err.Error())
			}
		}
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 4 * time.Second}
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		provider := req.Header.Get("X-Audi-E5")
		r := sites[provider]
		if req.Host != address || req.Header.Get("Origin") != "local://local" {
			http.Error(w, "BeamNG display only.", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r == nil {
			http.Error(w, "BeamNG display only.", http.StatusForbidden)
			return
		}
		switch {
		case req.Method == "GET" && req.URL.Path == "/frame":
			r.serveFrame(ctx, w, req)
		case req.Method == "POST" && req.URL.Path == "/input":
			r.serveInput(w, req)
		case req.Method == "POST" && req.URL.Path == "/close":
			r.mu.Lock()
			r.closeBrowser()
			r.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, req)
		}
	})
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			stop()
		}
	}()
	fmt.Println("Audi Display Manager is listening on 127.0.0.1:48158.")
	if *beamng != "" {
		path, err := filepath.Abs(*beamng)
		if err != nil {
			log.Fatal(err)
		}
		game := exec.Command(path, gameArgs...)
		game.Dir = filepath.Dir(path)
		if runtime.GOOS == "linux" && filepath.Base(game.Dir) == "BinLinux" {
			game.Dir = filepath.Dir(game.Dir)
		}
		if err := game.Start(); err != nil {
			log.Print(err)
			stop()
			return
		}
		go func() { _ = game.Wait(); stop() }()
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runRelay(ctx, server, sites)
	}()
	if desktop != nil {
		if err := runDesktop(ctx, desktop, sites); err != nil {
			showDesktopError(err.Error())
		}
		stop()
	}
	<-finished
}

func runRelay(ctx context.Context, server *http.Server, sites map[string]*relay) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			for _, r := range sites {
				r.idle()
			}
		case <-ctx.Done():
			_ = server.Close()
			for _, r := range sites {
				r.mu.Lock()
				r.closeBrowser()
				r.mu.Unlock()
				r.browsers.Wait()
			}
			return
		}
	}
}
