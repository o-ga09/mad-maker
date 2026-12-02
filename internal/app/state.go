package app

// State はアプリの状態遷移を保持する。Ebitengine に依存しない。
type State struct {
	quit bool
}

// RequestQuit は終了を要求する。
func (s *State) RequestQuit() {
	s.quit = true
}

// QuitRequested は終了が要求されているかを返す。
func (s *State) QuitRequested() bool {
	return s.quit
}
