package app

import (
	"strings"
	"testing"

	"github.com/o-ga09/mad-maker/internal/editor"
)

var (
	imgs  = editor.DropItem{Kind: editor.DropImages, Path: "/m/images"}
	music = editor.DropItem{Kind: editor.DropAudio, Path: "/m/song.mp3"}
)

func TestScreenText(t *testing.T) {
	s := editor.NewState(editor.StateInit{})
	s.Drop(imgs)
	got := ScreenText(&s)
	for _, want := range []string{"Drop", "images", "(waiting)"} {
		if !strings.Contains(got, want) {
			t.Errorf("ScreenText に %q がない: %q", want, got)
		}
	}
	s.Drop(music)
	if got := ScreenText(&s); !strings.Contains(got, "Loading") {
		t.Errorf("読み込み中の表示がない: %q", got)
	}
	s.LoadFailed(editor.ProblemNoImages, "")
	if got := ScreenText(&s); !strings.Contains(got, "No images") {
		t.Errorf("エラーの表示がない: %q", got)
	}
}
