package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestWindowsScreencast(t *testing.T) {
	if findBrowser() == "" {
		t.Skip("Chromium browser not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 28*time.Second)
	r := &relay{provider: "youtube", ready: make(chan struct{})}
	defer func() {
		cancel()
		r.browsers.Wait()
	}()
	req := httptest.NewRequest(http.MethodGet, "/frame", nil)
	var browser context.Context
	for range 60 {
		writer := httptest.NewRecorder()
		r.serveFrame(ctx, writer, req)
		if writer.Code == 200 {
			frame := writer.Body.Bytes()
			if len(frame) < 2 || frame[0] != 255 || frame[1] != 216 || writer.Header().Get("X-Audi-Frame") == "" {
				t.Fatal("invalid JPEG or missing frame sequence")
			}
			r.mu.Lock()
			if r.session != nil {
				browser = r.session.ctx
			}
			r.mu.Unlock()
			if browser != nil {
				break
			}
		} else if !strings.HasPrefix(writer.Body.String(), "Starting the guest browser") {
			t.Fatalf("helper did not start: %s", writer.Body.String())
		}
	}
	if browser == nil {
		t.Fatal("no browser session")
	}
	var location string
	if err := chromedp.Run(browser, chromedp.Location(&location)); err != nil {
		t.Fatal(err)
	}
	if !allowedSiteDocument("youtube", location) {
		t.Fatalf("unexpected page: %q", location)
	}
	err := chromedp.Run(browser, chromedp.WaitReady("body", chromedp.ByQuery), chromedp.Evaluate("(() => {"+
		"const layer = document.createElement('div');"+
		"layer.style.cssText = 'position:fixed;inset:0;z-index:999999;background:white';"+
		"document.body.replaceChildren(layer);"+
		"let n = 0; setInterval(() => { layer.style.background = 'hsl(' + (++n % 360) + ',100%,50%)'; }, 16);"+
		"})()", nil))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	start := time.Now()
	for time.Since(start) < 2*time.Second {
		writer := httptest.NewRecorder()
		r.serveFrame(ctx, writer, req)
		if writer.Code == 200 {
			count++
			req.Header.Set("X-Audi-Frame", writer.Header().Get("X-Audi-Frame"))
		}
	}
	t.Logf("%d distinct composited frames in %.2fs", count, time.Since(start).Seconds())
	if count < 4 {
		t.Fatal("screencast did not keep delivering updated frames")
	}
	err = chromedp.Run(browser, chromedp.Evaluate("(() => {"+
		"const button=document.createElement('button');"+
		"button.style.cssText='position:fixed;left:0;top:0;width:150px;height:80px;z-index:2147483647';"+
		"button.onclick=async()=>{"+
		" const audio=new AudioContext(), tone=audio.createOscillator(), output=audio.createMediaStreamDestination();"+
		" const canvas=document.createElement('canvas'), screen=canvas.getContext('2d');"+
		" screen.fillRect(0,0,10,10); const stream=canvas.captureStream(12);"+
		" stream.addTrack(output.stream.getAudioTracks()[0]);"+
		" tone.connect(output); tone.start(); await audio.resume();"+
		" const video=document.createElement('video'); video.srcObject=stream; document.body.append(video);"+
		" await video.play(); screen.fillRect(0,0,10,10);"+
		"}; document.body.append(button)"+
		"})()", nil), chromedp.MouseClickXY(40, 30))
	if err != nil {
		t.Fatal(err)
	}
	var mediaPlaying bool
	if err := chromedp.Run(browser, chromedp.Poll(`(() => {
    const video = document.querySelector("video");
    return Boolean(video && !video.paused && !video.muted && video.volume > 0 && video.currentTime > .1);
  })()`, &mediaPlaying, chromedp.WithPollingTimeout(4*time.Second))); err != nil || !mediaPlaying {
		t.Fatalf("unmuted guest browser playback did not start: %v", err)
	}
	if err := chromedp.Run(browser, chromedp.Evaluate(`(() => {
    const player = document.createElement('div'); player.id = 'movie_player';
    const button = document.createElement('button'); button.className = 'ytp-fullscreen-button';
    player.append(document.querySelector('video'), button); document.body.append(player);
    button.click(); return player.classList.contains('audi-video-fullscreen') &&
      getComputedStyle(player).position === 'fixed' && getComputedStyle(document.documentElement).zoom === '1';
  })()`, &mediaPlaying)); err != nil || !mediaPlaying {
		t.Fatalf("YouTube player did not fill the guest viewport: %v", err)
	}
	var restored bool
	if err := chromedp.Run(browser, chromedp.Evaluate(`(() => {
    document.querySelector('.ytp-fullscreen-button').click();
    return !document.documentElement.classList.contains('audi-youtube-fullscreen');
  })()`, &restored)); err != nil || !restored {
		t.Fatalf("YouTube player did not leave fullscreen: %v", err)
	}
}

func TestDocumentScope(t *testing.T) {
	for _, path := range []string{
		"https://accounts.google.com/signin",
		"https://accounts.google.com/ServiceLogin",
		"https://www.youtube.com/login",
		"https://www.youtube.com.evil.example/",
	} {
		if allowedSiteDocument("youtube", path) || allowedSiteDocument("bilibili", path) {
			t.Fatalf("allowed unexpected page: %s", path)
		}
	}
	if !allowedSiteDocument("youtube", "https://www.youtube.com/results?search_query=Audi+E5") {
		t.Fatal("public YouTube search was rejected")
	}
	if !allowedSiteDocument("bilibili", "https://search.bilibili.com/all?keyword=Audi+E5") {
		t.Fatal("public Bilibili search was rejected")
	}
}

func TestBilibiliHomepage(t *testing.T) {
	if findBrowser() == "" {
		t.Skip("Chromium browser not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 42*time.Second)
	r := &relay{provider: "bilibili", ready: make(chan struct{})}
	defer func() { cancel(); r.browsers.Wait() }()
	r.start(ctx)
	var browser context.Context
	for browser == nil && ctx.Err() == nil {
		r.mu.Lock()
		problem := r.problem
		if r.session != nil {
			browser = r.session.ctx
		}
		r.mu.Unlock()
		if problem != "" {
			t.Fatal(problem)
		}
		time.Sleep(80 * time.Millisecond)
	}
	if browser == nil {
		t.Fatal("Bilibili browser did not become ready")
	}
	var location, title string
	if err := chromedp.Run(browser, chromedp.WaitReady("body", chromedp.ByQuery), chromedp.Location(&location), chromedp.Title(&title)); err != nil {
		t.Fatal(err)
	}
	if !allowedSiteDocument("bilibili", location) || title == "" {
		t.Fatalf("Bilibili did not load at %q (%q)", location, title)
	}
	t.Logf("Bilibili homepage title: %s", title)
}

func TestBrowserDestination(t *testing.T) {
	for _, address := range []string{
		"http://example.org", "https://127.0.0.1", "https://127.1", "https://0x7f.0x0.0x0.0x1",
		"https://router.local", "https://192.168.0.1", "https://user@example.org", "https://example.org:8080",
	} {
		if allowedSiteDocument("browser", address) || browserDestination(address) != "" {
			t.Errorf("accepted a restricted destination: %s", address)
		}
	}
	if got := browserDestination("example.org/docs"); got != "https://example.org/docs" {
		t.Errorf("address = %q", got)
	}
	if got := browserDestination("BeamNG maps"); got != "https://duckduckgo.com/?q=BeamNG+maps" {
		t.Errorf("search = %q", got)
	}
	if !allowedSiteDocument("browser", "https://www.wikipedia.org/") {
		t.Fatal("public site was rejected")
	}
}

func TestBrowserKeyboardFocus(t *testing.T) {
	if findBrowser() == "" {
		t.Skip("Chromium browser not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><input id=audi-key-test>"))
	}))
	defer fixture.Close()
	r := &relay{provider: "browser", musicURL: fixture.URL + "/", ready: make(chan struct{})}
	defer func() { cancel(); r.browsers.Wait() }()
	r.start(ctx)
	var browser context.Context
	for browser == nil && ctx.Err() == nil {
		r.mu.Lock()
		problem := r.problem
		if r.session != nil {
			browser = r.session.ctx
		}
		r.mu.Unlock()
		if problem != "" {
			t.Fatal(problem)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if browser == nil {
		t.Fatal("browser did not start")
	}
	if err := chromedp.Run(browser, chromedp.Navigate(fixture.URL+"/"), chromedp.Click("#audi-key-test", chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	focusSeen := false
	for time.Now().Before(deadline) {
		out := httptest.NewRecorder()
		r.serveFrame(ctx, out, httptest.NewRequest(http.MethodGet, "/frame", nil))
		if strings.HasSuffix(out.Header().Get("X-Audi-Edit"), ",true") {
			focusSeen = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !focusSeen {
		var details string
		_ = chromedp.Run(browser, chromedp.Evaluate(`typeof window.audie5TextFocus + ":" + document.activeElement.id`, &details))
		t.Fatalf("no keyboard-open signal (%s)", details)
	}
	out := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/input", strings.NewReader(`{"type":"type","query":"abc 123"}`))
	r.serveInput(out, request)
	if out.Code != 204 {
		t.Fatalf("input status: %d %s", out.Code, out.Body.String())
	}
	var value string
	if err := chromedp.Run(browser, chromedp.Value("#audi-key-test", &value, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if value != "abc 123" {
		t.Fatalf("keyboard input = %q", value)
	}
}
