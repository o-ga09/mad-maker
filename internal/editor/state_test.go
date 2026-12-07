package editor

import (
	"testing"
	"time"

	"github.com/o-ga09/mad-maker/internal/effect"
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

// preview は素材が揃い、読み込みに成功してプレビュー可能になった状態を返す。
func preview(init StateInit, d DetectResult) State {
	init.ImagesDir, init.AudioPath = "/m", "/a"
	s := NewState(init)
	s.LoadSucceeded(d)
	return s
}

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

func TestStateSetMode(t *testing.T) {
	tests := []struct {
		name   string
		s      State
		set    BPMMode
		want   BPMMode
		wantOK bool
	}{
		{"自動 → 手動", preview(StateInit{}, detected(128, 0)), BPMManual, BPMManual, true},
		{"手動 → 自動", preview(StateInit{BPM: 100}, detected(128, 0)), BPMAuto, BPMAuto, true},
		{"同じモードなら変わらない", preview(StateInit{}, detected(128, 0)), BPMAuto, BPMAuto, false},
		{"検出できていないと自動にできない", preview(StateInit{BPM: 100}, DetectResult{Err: "x"}), BPMAuto, BPMManual, false},
		{"プレビュー可能でなければ無効", NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"}), BPMManual, BPMAuto, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.s
			if got := s.SetMode(tt.set); got != tt.wantOK || s.Mode() != tt.want {
				t.Errorf("SetMode(%v) = %v, mode=%v, want %v, %v", tt.set, got, s.Mode(), tt.wantOK, tt.want)
			}
		})
	}
}

func TestStateSetBeatsPerSwitch(t *testing.T) {
	tests := []struct {
		name   string
		s      State
		set    int
		want   int
		wantOK bool
	}{
		{"1 → 4", preview(StateInit{}, detected(128, 0)), 4, 4, true},
		{"4 → 2", preview(StateInit{BeatsPerSwitch: 4}, detected(128, 0)), 2, 2, true},
		{"同じ値は変わらない", preview(StateInit{BeatsPerSwitch: 2}, detected(128, 0)), 2, 2, false},
		{"選べない値は無視", preview(StateInit{}, detected(128, 0)), 3, 1, false},
		{"0 は無視", preview(StateInit{}, detected(128, 0)), 0, 1, false},
		{"プレビュー可能でなければ無効", NewState(StateInit{}), 2, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.s
			if got := s.SetBeatsPerSwitch(tt.set); got != tt.wantOK || s.BeatsPerSwitch() != tt.want {
				t.Errorf("SetBeatsPerSwitch(%d) = %v, got %d, want %v, %d", tt.set, got, s.BeatsPerSwitch(), tt.wantOK, tt.want)
			}
		})
	}
}

func TestStateEffectSwitches(t *testing.T) {
	s := preview(StateInit{}, detected(128, 0))
	for _, k := range []effect.Kind{effect.Flash, effect.Zoom, effect.Shake} {
		if !s.EffectEnabled(k) {
			t.Errorf("%v は最初はオン", k)
		}
	}
	if s.EffectEnabled(effect.None) {
		t.Error("None はスイッチの対象ではない")
	}
	if !s.SetEffectEnabled(effect.Zoom, false) || s.EffectEnabled(effect.Zoom) || !s.EffectEnabled(effect.Flash) {
		t.Error("ズームだけがオフになるはず")
	}
	if s.SetEffectEnabled(effect.Zoom, false) {
		t.Error("同じ値は変更なし")
	}
	if s.SetEffectEnabled(effect.None, false) {
		t.Error("None は変えられない")
	}
	loading := NewState(StateInit{ImagesDir: "/m", AudioPath: "/a"})
	if loading.SetEffectEnabled(effect.Flash, false) {
		t.Error("プレビュー可能でなければ無効")
	}
}

func TestStateMaskEffects(t *testing.T) {
	all := effect.State{FlashAlpha: 0.5, Zoom: 1.1, ShakeX: 3, ShakeY: -4}
	tests := []struct {
		name string
		off  []effect.Kind
		in   effect.State
		want effect.State
	}{
		{"すべてオン", nil, all, all},
		{"フラッシュをオフ", []effect.Kind{effect.Flash}, all, effect.State{Zoom: 1.1, ShakeX: 3, ShakeY: -4}},
		{"ズームをオフ", []effect.Kind{effect.Zoom}, all, effect.State{FlashAlpha: 0.5, Zoom: 1, ShakeX: 3, ShakeY: -4}},
		{"シェイクをオフ", []effect.Kind{effect.Shake}, all, effect.State{FlashAlpha: 0.5, Zoom: 1.1}},
		{"すべてオフ", []effect.Kind{effect.Flash, effect.Zoom, effect.Shake}, all, effect.State{Zoom: 1}},
		{"何もない拍は変わらない", []effect.Kind{effect.Flash}, effect.State{Zoom: 1}, effect.State{Zoom: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := preview(StateInit{}, detected(128, 0))
			for _, k := range tt.off {
				s.SetEffectEnabled(k, false)
			}
			if got := s.MaskEffects(tt.in); got != tt.want {
				t.Errorf("MaskEffects = %+v, want %+v", got, tt.want)
			}
		})
	}
}
