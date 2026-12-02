package app

import (
	"strings"
	"testing"
	"time"
)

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

var (
	imgs  = DropItem{DropImages, "/m/images"}
	music = DropItem{DropAudio, "/m/song.mp3"}
)

func detected(bpm float64, offset time.Duration) DetectResult {
	return DetectResult{Detected: true, BPM: bpm, Offset: offset}
}

func TestClassifyDrop(t *testing.T) {
	tests := []struct {
		path  string
		isDir bool
		want  DropKind
	}{
		{"/a/images", true, DropImages},
		{"/a/images.mp3", true, DropImages},
		{"/a/song.mp3", false, DropAudio},
		{"/a/song.WAV", false, DropAudio},
		{"/a/pic.png", false, DropUnsupported},
		{"/a/song.ogg", false, DropUnsupported},
		{"/a/noext", false, DropUnsupported},
	}
	for _, tt := range tests {
		if got := ClassifyDrop(tt.path, tt.isDir); got != tt.want {
			t.Errorf("ClassifyDrop(%q, %v) = %v, want %v", tt.path, tt.isDir, got, tt.want)
		}
	}
}

func TestNewStateDefaults(t *testing.T) {
	tests := []struct {
		name      string
		init      StateInit
		wantPhase Phase
		wantMode  BPMMode
		wantSw    int
		wantBPM   float64
	}{
		{"引数なしは素材待ち・自動・1 拍", StateInit{}, PhaseWaiting, BPMAuto, 1, 120},
		{"片方だけなら素材待ち", StateInit{ImagesDir: "/m"}, PhaseWaiting, BPMAuto, 1, 120},
		{"両方あれば読み込み中", StateInit{ImagesDir: "/m", AudioPath: "/a.mp3"}, PhaseLoading, BPMAuto, 1, 120},
		{"-bpm 指定は手動指定", StateInit{ImagesDir: "/m", AudioPath: "/a.mp3", BPM: 90.5}, PhaseLoading, BPMManual, 1, 90.5},
		{"切り替え間隔の指定", StateInit{BeatsPerSwitch: 4}, PhaseWaiting, BPMAuto, 4, 120},
		{"不正な間隔は既定値", StateInit{BeatsPerSwitch: 3}, PhaseWaiting, BPMAuto, 1, 120},
		{"範囲外の BPM は無視", StateInit{BPM: 1000}, PhaseWaiting, BPMAuto, 1, 120},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewState(tt.init)
			if s.Phase() != tt.wantPhase || s.Mode() != tt.wantMode || s.BeatsPerSwitch() != tt.wantSw {
				t.Errorf("phase=%v mode=%v sw=%d", s.Phase(), s.Mode(), s.BeatsPerSwitch())
			}
			if s.manualBPM != tt.wantBPM {
				t.Errorf("manualBPM = %v, want %v", s.manualBPM, tt.wantBPM)
			}
		})
	}
}

func TestStateDrop(t *testing.T) {
	tests := []struct {
		name      string
		items     []DropItem
		wantLoad  bool
		wantPhase Phase
		wantProb  ProblemKind
	}{
		{"画像だけは素材待ち", []DropItem{imgs}, false, PhaseWaiting, ProblemNone},
		{"音楽だけは素材待ち", []DropItem{music}, false, PhaseWaiting, ProblemNone},
		{"同時に両方で読み込み開始", []DropItem{imgs, music}, true, PhaseLoading, ProblemNone},
		{"対応外だけなら状態は変わらず問題を記録", []DropItem{{DropUnsupported, "/x.txt"}}, false, PhaseWaiting, ProblemUnsupportedFile},
		{"対応外が混ざっても有効な方は受け取る", []DropItem{{DropUnsupported, "/x.txt"}, imgs, music}, true, PhaseLoading, ProblemNone},
		{"空のドロップ", nil, false, PhaseWaiting, ProblemNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewState(StateInit{})
			if got := s.Drop(tt.items...); got != tt.wantLoad {
				t.Errorf("Drop = %v, want %v", got, tt.wantLoad)
			}
			if s.Phase() != tt.wantPhase || s.Problem().Kind != tt.wantProb {
				t.Errorf("phase=%v problem=%v", s.Phase(), s.Problem().Kind)
			}
		})
	}
}

func TestStateDropAfterAndWhileLoading(t *testing.T) {
	s := NewState(StateInit{})
	s.Drop(imgs)
	if !s.Drop(music) || s.Phase() != PhaseLoading {
		t.Fatalf("2 回に分けたドロップでも揃えば読み込み開始: %v", s.Phase())
	}
	if s.Drop(DropItem{DropAudio, "/other.wav"}) || s.AudioPath() != "/m/song.mp3" {
		t.Error("読み込み中のドロップは無視されるはず")
	}
}

func TestStateTransitions(t *testing.T) {
	t.Run("読み込み成功でプレビュー可能、ドロップし直しで読み込み中", func(t *testing.T) {
		s := NewState(StateInit{})
		s.Drop(imgs, music)
		s.LoadSucceeded(detected(120, 0))
		if s.Phase() != PhasePreview {
			t.Fatalf("phase = %v", s.Phase())
		}
		if !s.Drop(DropItem{DropAudio, "/b.wav"}) || s.Phase() != PhaseLoading || s.ImagesDir() != "/m/images" {
			t.Errorf("画像フォルダは保ったまま読み込み直すはず: %v %q", s.Phase(), s.ImagesDir())
		}
	})
	t.Run("失敗でエラー、ドロップし直しで読み込み中", func(t *testing.T) {
		s := NewState(StateInit{})
		s.Drop(imgs, music)
		s.LoadFailed(ProblemNoImages, "detail")
		if s.Phase() != PhaseError || s.Problem().Kind != ProblemNoImages {
			t.Fatalf("phase=%v problem=%v", s.Phase(), s.Problem())
		}
		if !s.Drop(DropItem{DropImages, "/other"}) || s.Phase() != PhaseLoading || s.Problem().Kind != ProblemNone {
			t.Errorf("phase=%v problem=%v", s.Phase(), s.Problem())
		}
	})
	t.Run("読み込み中でなければ結果は無視", func(t *testing.T) {
		s := NewState(StateInit{})
		s.LoadSucceeded(detected(120, 0))
		s.LoadFailed(ProblemLoadFailed, "x")
		if s.Phase() != PhaseWaiting {
			t.Errorf("phase = %v", s.Phase())
		}
	})
	t.Run("検出失敗は手動指定に切り替えて問題を出す", func(t *testing.T) {
		s := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"})
		s.LoadSucceeded(DetectResult{Err: "no beat"})
		if s.Phase() != PhasePreview || s.Mode() != BPMManual || s.Problem().Kind != ProblemDetectFailed {
			t.Errorf("phase=%v mode=%v problem=%v", s.Phase(), s.Mode(), s.Problem())
		}
		s.ToggleMode()
		if s.Mode() != BPMManual {
			t.Error("未検出のときは自動検出に戻せないはず")
		}
	})
}

func TestStateParams(t *testing.T) {
	const off = 300 * time.Millisecond
	preview := func(init StateInit, d DetectResult) State {
		init.ImagesDir, init.AudioPath = "/m", "/a"
		s := NewState(init)
		s.LoadSucceeded(d)
		return s
	}
	tests := []struct {
		name       string
		s          State
		wantBPM    float64
		wantOffset time.Duration
	}{
		{"自動検出は検出値", preview(StateInit{}, detected(128, off)), 128, off},
		{"-bpm 指定でも検出済みならオフセットを使う", preview(StateInit{BPM: 100}, detected(128, off)), 100, off},
		{"未検出の手動指定はオフセット 0", preview(StateInit{}, DetectResult{Err: "x"}), DefaultBPM, 0},
		{"未検出で -bpm 指定", preview(StateInit{BPM: 100}, DetectResult{Err: "x"}), 100, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bpm, offset := tt.s.Params()
			if bpm != tt.wantBPM || offset != tt.wantOffset {
				t.Errorf("Params = %v, %v; want %v, %v", bpm, offset, tt.wantBPM, tt.wantOffset)
			}
		})
	}
}

func TestStateToggleMode(t *testing.T) {
	s := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"})
	s.ToggleMode() // 読み込み中は無効
	if s.Mode() != BPMAuto {
		t.Fatal("プレビュー可能になるまで切り替えられないはず")
	}
	s.LoadSucceeded(detected(128, 300*time.Millisecond))
	s.ToggleMode()
	bpm, offset := s.Params()
	if s.Mode() != BPMManual || bpm != 128 || offset != 300*time.Millisecond {
		t.Errorf("手動へ: mode=%v bpm=%v offset=%v", s.Mode(), bpm, offset)
	}
	s.AdjustBPM(1)
	s.ToggleMode()
	if s.Mode() != BPMAuto {
		t.Fatal("自動検出へ戻るはず")
	}
	s.ToggleMode()
	if bpm, _ := s.Params(); bpm != 129 {
		t.Errorf("手動 BPM は保持されるはず: %v", bpm)
	}
}

func TestStateAdjustBPM(t *testing.T) {
	tests := []struct {
		name        string
		start       float64
		delta       float64
		want        float64
		wantChanged bool
	}{
		{"+1", 120, BPMStep, 121, true},
		{"-1", 120, -BPMStep, 119, true},
		{"Shift で +0.1", 120, BPMFineStep, 120.1, true},
		{"0.1 の累積誤差を丸める", 120.2, BPMFineStep, 120.3, true},
		{"上限で止まる", MaxBPM, BPMStep, MaxBPM, false},
		{"下限で止まる", MinBPM + 0.5, -BPMStep, MinBPM, true},
		{"下限ちょうどからは動かない", MinBPM, -BPMStep, MinBPM, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a", BPM: tt.start})
			s.LoadSucceeded(detected(100, 0))
			if got := s.AdjustBPM(tt.delta); got != tt.wantChanged {
				t.Errorf("changed = %v, want %v", got, tt.wantChanged)
			}
			if bpm, _ := s.Params(); bpm != tt.want {
				t.Errorf("bpm = %v, want %v", bpm, tt.want)
			}
		})
	}
	t.Run("自動検出中は動かない", func(t *testing.T) {
		s := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"})
		s.LoadSucceeded(detected(100, 0))
		if s.AdjustBPM(1) {
			t.Error("自動検出中は変えられないはず")
		}
	})
}

func TestStateCycleBeatsPerSwitch(t *testing.T) {
	s := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"})
	if s.CycleBeatsPerSwitch() {
		t.Fatal("プレビュー可能になるまで変えられないはず")
	}
	s.LoadSucceeded(detected(100, 0))
	for _, want := range []int{2, 4, 1, 2} {
		if !s.CycleBeatsPerSwitch() || s.BeatsPerSwitch() != want {
			t.Fatalf("BeatsPerSwitch = %d, want %d", s.BeatsPerSwitch(), want)
		}
	}
}

func TestScreenText(t *testing.T) {
	s := NewState(StateInit{})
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
	s.LoadFailed(ProblemNoImages, "")
	if got := ScreenText(&s); !strings.Contains(got, "No images") {
		t.Errorf("エラーの表示がない: %q", got)
	}
}
