package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMusicLibraryUsesRenamedAudi(t *testing.T) {
	mods := t.TempDir()
	car, err := os.Create(filepath.Join(mods, "My renamed car.zip"))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(car)
	for _, name := range []string{"vehicles/audie5/info.json", "vehicles/audie5/cockpit/main.html", "vehicles/audie5/cockpit/art/track-1.wav"} {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte("test archive member")); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = car.Close(); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	library, err := openLibrary(folder)
	if err != nil {
		t.Fatal(err)
	}
	library.scanMod(mods)
	view := library.view()
	if view.Mod != "My renamed car.zip" || len(view.Tracks) != 1 || view.Tracks[0].Title != "Glass Highway" {
		t.Fatalf("unexpected library: %+v", view)
	}
	track, err := library.importTrack("New track.wav", strings.NewReader(strings.Repeat("x", 100)))
	if err != nil {
		t.Fatal(err)
	}
	if err = library.renameTrack(track.ID, "Renamed track"); err != nil {
		t.Fatal(err)
	}
	var cover bytes.Buffer
	if err = png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err = library.setCover(track.ID, &cover); err != nil {
		t.Fatal(err)
	}
	if err = library.removeTrack(view.Tracks[0].ID); err != nil {
		t.Fatal(err)
	}
	library, err = openLibrary(folder)
	if err != nil {
		t.Fatal(err)
	}
	library.scanMod(mods)
	songs := library.view().Tracks
	if len(songs) != 1 || songs[0].Title != "Renamed track" || songs[0].Cover == "" {
		t.Fatalf("changes were not saved: %+v", songs)
	}
	if err = library.removeTrack(track.ID); err != nil {
		t.Fatal(err)
	}
	if len(library.view().Tracks) != 0 {
		t.Fatal("removed tracks are still in the library")
	}
	if _, err = os.Stat(car.Name()); err != nil {
		t.Fatal("stock removal changed the vehicle ZIP", err)
	}
}
