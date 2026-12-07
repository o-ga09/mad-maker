package app

import "testing"

func TestExportProgressText(t *testing.T) {
	if got, want := ExportProgressText(12, 300), "Exporting... 12 / 300 frames  (Esc: cancel)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
