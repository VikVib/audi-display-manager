package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

func TestMusicPlayer(t *testing.T) {
	if findBrowser() == "" {
		t.Skip("Chromium browser is unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	sites := map[string]*relay{}
	manager, err := startManager(ctx, filepath.Join(t.TempDir(), "rendezvous"), sites, cancel)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	r := sites["music"]
	defer func() { cancel(); r.browsers.Wait(); manager.close() }()
	sample := bytes.NewBufferString("RIFF")
	for _, field := range []any{uint32(96036), [8]byte{'W', 'A', 'V', 'E', 'f', 'm', 't', ' '}, uint32(16), uint16(1), uint16(1), uint32(24000), uint32(48000), uint16(2), uint16(16), [4]byte{'d', 'a', 't', 'a'}, uint32(96000)} {
		if err := binary.Write(sample, binary.LittleEndian, field); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 48000 {
		if err := binary.Write(sample, binary.LittleEndian, int16(6000*math.Sin(float64(i)*2*math.Pi*260/24000))); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, manager.game+"api/music", sample)
	req.Header.Set("X-Audi-Track", url.PathEscape("Cabin test.wav"))
	if err := manager.addTrack(httptest.NewRecorder(), req); err != nil {
		t.Fatal(err)
	}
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
		t.Fatal("No browser session")
	}
	var state string
	if err = chromedp.Run(browser,
		chromedp.WaitVisible("audio", chromedp.ByQuery),
		chromedp.Text("#track", &state, chromedp.ByQuery)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(state, "Cabin test") {
		t.Fatalf("Wrong track label: %q", state)
	}
	if err = chromedp.Run(browser, chromedp.Evaluate("document.querySelector('audio').play()", nil, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true).WithUserGesture(true)
	})); err != nil {
		t.Fatal(err)
	}
	var playing bool
	err = chromedp.Run(browser, chromedp.Poll(`(() => {
    const audio = document.querySelector("audio");
    return Boolean(audio && !audio.paused && !audio.muted && audio.volume > 0 && audio.currentTime > .1);
  })()`, &playing, chromedp.WithPollingTimeout(4*time.Second)))
	if err != nil || !playing {
		t.Fatalf("Desktop browser did not play the track: %v", err)
	}
}
