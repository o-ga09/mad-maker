package app

import "testing"

func TestStateQuit(t *testing.T) {
	tests := []struct {
		name    string
		request bool
		want    bool
	}{
		{name: "初期状態では終了要求がない", request: false, want: false},
		{name: "RequestQuit 後は終了要求がある", request: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s State
			if tt.request {
				s.RequestQuit()
			}
			if got := s.QuitRequested(); got != tt.want {
				t.Errorf("QuitRequested() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestStateQuitIdempotent(t *testing.T) {
	var s State
	s.RequestQuit()
	s.RequestQuit()
	if !s.QuitRequested() {
		t.Error("QuitRequested() = false, want true")
	}
}
