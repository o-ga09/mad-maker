package editor

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/o-ga09/mad-maker/internal/effect"
)

// Phase は画面の状態（素材待ち → 読み込み中 → プレビュー可能 / エラー）。
type Phase int

// 画面の状態。
const (
	PhaseWaiting Phase = iota // 素材待ち（画像フォルダと音楽ファイルが揃っていない）
	PhaseLoading              // 読み込み中
	PhasePreview              // プレビュー可能
	PhaseError                // エラー
)

// BPMMode は BPM の決め方。
type BPMMode int

// BPM のモード。
const (
	BPMAuto   BPMMode = iota // 自動検出
	BPMManual                // 手動指定
)

// BPM の手動指定の範囲と、既定値。
const (
	MinBPM        = 20.0
	MaxBPM        = 400.0
	DefaultBPM    = 120.0
	BPMStep       = 1.0
	BPMFineStep   = 0.1
	defaultSwitch = 1
)

// beatsPerSwitchChoices は切り替え間隔の選択肢（拍）。
var beatsPerSwitchChoices = [...]int{1, 2, 4}

// effectKinds は effect.Kind の数（None を含む）。
const effectKinds = int(effect.Shake) + 1

// ValidBeatsPerSwitch は n が選べる切り替え間隔（1 / 2 / 4 拍）かを返す。
func ValidBeatsPerSwitch(n int) bool {
	for _, c := range beatsPerSwitchChoices {
		if n == c {
			return true
		}
	}
	return false
}

// ValidBPM は手動指定できる BPM かを返す。
func ValidBPM(bpm float64) bool {
	return !math.IsNaN(bpm) && bpm >= MinBPM && bpm <= MaxBPM
}

// DropKind はドロップされたものの種類。
type DropKind int

// ドロップされたものの種類。
const (
	DropUnsupported DropKind = iota
	DropImages               // フォルダ → 画像フォルダ
	DropAudio                // .mp3 / .wav → 音楽ファイル
)

// ClassifyDrop はドロップされたパスの種類を返す。フォルダは画像フォルダ、.mp3 / .wav は音楽ファイル。
func ClassifyDrop(path string, isDir bool) DropKind {
	if isDir {
		return DropImages
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".wav":
		return DropAudio
	}
	return DropUnsupported
}

// ProblemKind は画面に出す問題の種類。
type ProblemKind int

// 問題の種類。
const (
	ProblemNone            ProblemKind = iota
	ProblemUnsupportedFile             // 対応していない形式
	ProblemNoImages                    // 画像が 0 枚
	ProblemLoadFailed                  // 壊れたファイルなど、読み込みの失敗
	ProblemDetectFailed                // BPM の自動検出に失敗
)

// Problem は画面に出す問題。Detail は詳細（ログ用）で、画面には出さない。
type Problem struct {
	Kind   ProblemKind
	Detail string
}

// DetectResult は BPM の自動検出の結果。
type DetectResult struct {
	Detected bool // 検出できたか
	BPM      float64
	Offset   time.Duration
	Err      string // 検出できなかった理由
}

// StateInit は起動時の指定（コマンドライン引数）。
type StateInit struct {
	ImagesDir      string
	AudioPath      string
	BPM            float64 // 0 以下なら自動検出
	BeatsPerSwitch int     // 0 なら既定値
}

// State はアプリの状態遷移と設定を保持する。Ebitengine に依存しない。
type State struct {
	quit bool

	phase     Phase
	imagesDir string
	audioPath string
	problem   Problem

	mode           BPMMode
	manualBPM      float64
	manualSet      bool // 手動 BPM を -bpm かキー操作で決めたか
	beatsPerSwitch int
	detect         DetectResult
	effectOff      [effectKinds]bool // オフにしたエフェクトの種類（添字は effect.Kind）
}

// NewState は起動時の指定から State を作る。画像フォルダと音楽ファイルが揃っていれば読み込み中から始める。
func NewState(init StateInit) State {
	s := State{
		imagesDir:      init.ImagesDir,
		audioPath:      init.AudioPath,
		manualBPM:      DefaultBPM,
		beatsPerSwitch: defaultSwitch,
	}
	if ValidBeatsPerSwitch(init.BeatsPerSwitch) {
		s.beatsPerSwitch = init.BeatsPerSwitch
	}
	if ValidBPM(init.BPM) {
		s.mode = BPMManual
		s.manualBPM = init.BPM
		s.manualSet = true
	}
	if s.materialsReady() {
		s.phase = PhaseLoading
	}
	return s
}

func (s *State) materialsReady() bool {
	return s.imagesDir != "" && s.audioPath != ""
}

// RequestQuit は終了を要求する。
func (s *State) RequestQuit() {
	s.quit = true
}

// QuitRequested は終了が要求されているかを返す。
func (s *State) QuitRequested() bool {
	return s.quit
}

// Phase は現在の状態を返す。
func (s *State) Phase() Phase { return s.phase }

// ImagesDir は指定済みの画像フォルダ。未指定なら空。
func (s *State) ImagesDir() string { return s.imagesDir }

// AudioPath は指定済みの音楽ファイル。未指定なら空。
func (s *State) AudioPath() string { return s.audioPath }

// Problem は画面に出す問題を返す。なければ Kind が ProblemNone。
func (s *State) Problem() Problem { return s.problem }

// Mode は BPM のモード。
func (s *State) Mode() BPMMode { return s.mode }

// BeatsPerSwitch は何拍ごとに画像を切り替えるか。
func (s *State) BeatsPerSwitch() int { return s.beatsPerSwitch }

// DropItem はドロップされた 1 件。
type DropItem struct {
	Kind DropKind
	Path string
}

// Drop はドロップされた複数の項目をまとめて受け取る。読み込みを始めるべきとき true を返す。
// 読み込み中のドロップは無視する。対応していない形式は状態を変えず、問題として記録する。
// 1 回のドロップで画像フォルダと音楽ファイルが同時に来ても、両方を受け取ってから読み込みを始める。
func (s *State) Drop(items ...DropItem) (startLoad bool) {
	if s.phase == PhaseLoading {
		return false
	}
	changed := false
	for _, it := range items {
		switch it.Kind {
		case DropImages:
			s.imagesDir = it.Path
			changed = true
		case DropAudio:
			s.audioPath = it.Path
			changed = true
		default:
			s.problem = Problem{Kind: ProblemUnsupportedFile, Detail: it.Path}
		}
	}
	if !changed {
		return false
	}
	s.problem = Problem{}
	if s.materialsReady() {
		s.phase = PhaseLoading
		return true
	}
	s.phase = PhaseWaiting
	return false
}

// LoadSucceeded は読み込みと解析の成功を受け取り、プレビュー可能にする。
// 自動検出に失敗していたら、手動指定に切り替えて問題を記録する。
func (s *State) LoadSucceeded(d DetectResult) {
	if s.phase != PhaseLoading {
		return
	}
	s.detect = d
	s.phase = PhasePreview
	s.problem = Problem{}
	if !d.Detected {
		s.mode = BPMManual
		s.problem = Problem{Kind: ProblemDetectFailed, Detail: d.Err}
	} else if s.mode == BPMManual && !s.manualSet {
		s.manualBPM = d.BPM
	}
}

// LoadFailed は読み込みやタイムライン作成の失敗を受け取り、エラーにする。
// kind は ProblemNoImages か ProblemLoadFailed。素材待ちでは働かない。
func (s *State) LoadFailed(kind ProblemKind, detail string) {
	if s.phase == PhaseWaiting {
		return
	}
	s.phase = PhaseError
	s.problem = Problem{Kind: kind, Detail: detail}
}

// ToggleMode は自動検出と手動指定を切り替える。プレビュー可能なときだけ働く。
// 検出できていないときは自動検出に切り替えられない。
func (s *State) ToggleMode() {
	if s.phase != PhasePreview {
		return
	}
	if s.mode == BPMAuto {
		s.mode = BPMManual
		if !s.manualSet && s.detect.Detected {
			s.manualBPM = s.detect.BPM
		}
		return
	}
	if !s.detect.Detected {
		s.problem = Problem{Kind: ProblemDetectFailed, Detail: s.detect.Err}
		return
	}
	s.mode = BPMAuto
	s.problem = Problem{}
}

// AdjustBPM は手動指定の BPM を delta だけ動かす（0.1 刻みに丸め、範囲内に収める）。
// プレビュー可能かつ手動指定のときだけ働き、変わったら true を返す。
func (s *State) AdjustBPM(delta float64) bool {
	if s.phase != PhasePreview || s.mode != BPMManual {
		return false
	}
	next := math.Round((s.manualBPM+delta)*10) / 10
	next = math.Min(math.Max(next, MinBPM), MaxBPM)
	s.manualSet = true
	if next == s.manualBPM {
		return false
	}
	s.manualBPM = next
	return true
}

// CycleBeatsPerSwitch は切り替え間隔を 1 → 2 → 4 → 1 拍と進める。プレビュー可能なときだけ働く。
func (s *State) CycleBeatsPerSwitch() bool {
	if s.phase != PhasePreview {
		return false
	}
	for i, c := range beatsPerSwitchChoices {
		if c == s.beatsPerSwitch {
			s.beatsPerSwitch = beatsPerSwitchChoices[(i+1)%len(beatsPerSwitchChoices)]
			return true
		}
	}
	s.beatsPerSwitch = defaultSwitch
	return true
}

// Params は現在の設定で使う BPM とオフセットを返す。
// 手動指定のオフセットは、自動検出済みならその値、そうでなければ 0（D-03）。
func (s *State) Params() (bpm float64, offset time.Duration) {
	if s.mode == BPMAuto {
		return s.detect.BPM, s.detect.Offset
	}
	if s.detect.Detected {
		return s.manualBPM, s.detect.Offset
	}
	return s.manualBPM, 0
}

// SettingsText は設定の表示用文字列。
func (s *State) SettingsText() string {
	mode := "AUTO"
	if s.mode == BPMManual {
		mode = "MANUAL"
	}
	return fmt.Sprintf("BPM mode: %s  Switch every %d beat(s)", mode, s.beatsPerSwitch)
}

// SetMode は BPM のモードを mode にする。変わったら true を返す。
// ToggleMode と同じく、プレビュー可能なときだけ働き、検出できていないときは自動検出にできない。
func (s *State) SetMode(mode BPMMode) bool {
	if s.phase != PhasePreview || s.mode == mode {
		return false
	}
	s.ToggleMode()
	return s.mode == mode
}

// SetBeatsPerSwitch は切り替え間隔を n 拍（1 / 2 / 4）にする。プレビュー可能なときだけ働き、変わったら true を返す。
func (s *State) SetBeatsPerSwitch(n int) bool {
	if s.phase != PhasePreview || !ValidBeatsPerSwitch(n) || n == s.beatsPerSwitch {
		return false
	}
	s.beatsPerSwitch = n
	return true
}

// EffectEnabled は種類 k のエフェクトがオンかを返す（D-09）。フラッシュ・ズーム・シェイク以外は常に false。
func (s *State) EffectEnabled(k effect.Kind) bool {
	return k > effect.None && int(k) < effectKinds && !s.effectOff[k]
}

// SetEffectEnabled は種類 k のエフェクトをオン / オフにする。プレビュー可能なときだけ働き、変わったら true を返す。
// 割り当て規則とシードは変えない。オフの種類が割り当てられた拍は、MaskEffects で「なし」になる。
func (s *State) SetEffectEnabled(k effect.Kind, on bool) bool {
	if s.phase != PhasePreview || k <= effect.None || int(k) >= effectKinds || s.effectOff[k] == !on {
		return false
	}
	s.effectOff[k] = !on
	return true
}

// MaskEffects は e のうち、オフにした種類のエフェクトを打ち消した状態を返す。
// 1 つの拍には 1 種類のエフェクトしかないので、種類ごとの値を中立に戻せばよい。
func (s *State) MaskEffects(e effect.State) effect.State {
	if s.effectOff[effect.Flash] {
		e.FlashAlpha = 0
	}
	if s.effectOff[effect.Zoom] {
		e.Zoom = 1
	}
	if s.effectOff[effect.Shake] {
		e.ShakeX, e.ShakeY = 0, 0
	}
	return e
}

// Detect は BPM の自動検出の結果。読み込みに成功するまではゼロ値。
func (s *State) Detect() DetectResult { return s.detect }
