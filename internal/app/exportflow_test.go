package app

import "testing"

func TestExportFlow(t *testing.T) {
	type step struct {
		op        string // request-new / request-exists / yes / no / esc / finish
		wantAct   ExportAction
		wantPhase ExportPhase
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{"同名なしはすぐ書き出す", []step{
			{"request-new", ExportStart, ExportRunning},
		}},
		{"同名ありは確認 → Y で上書き", []step{
			{"request-exists", ExportNone, ExportConfirm},
			{"yes", ExportStart, ExportRunning},
		}},
		{"確認 → N でプレビューへ戻る", []step{
			{"request-exists", ExportNone, ExportConfirm},
			{"no", ExportNone, ExportIdle},
		}},
		{"確認 → Esc でプレビューへ戻る", []step{
			{"request-exists", ExportNone, ExportConfirm},
			{"esc", ExportNone, ExportIdle},
		}},
		{"書き出し中の Esc は中止", []step{
			{"request-new", ExportStart, ExportRunning},
			{"esc", ExportAbort, ExportIdle},
		}},
		{"完了すると待機に戻る", []step{
			{"request-new", ExportStart, ExportRunning},
			{"finish", ExportNone, ExportIdle},
			{"request-exists", ExportNone, ExportConfirm},
		}},
		{"確認中の E は無視", []step{
			{"request-exists", ExportNone, ExportConfirm},
			{"request-new", ExportNone, ExportConfirm},
		}},
		{"書き出し中の E・Y は無視", []step{
			{"request-new", ExportStart, ExportRunning},
			{"request-new", ExportNone, ExportRunning},
			{"yes", ExportNone, ExportRunning},
		}},
		{"待機中の Y・Esc・完了は何もしない", []step{
			{"yes", ExportNone, ExportIdle},
			{"esc", ExportNone, ExportIdle},
			{"finish", ExportNone, ExportIdle},
		}},
		{"確認中に完了を受けても確認のまま", []step{
			{"request-exists", ExportNone, ExportConfirm},
			{"finish", ExportNone, ExportConfirm},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var f ExportFlow
			for i, s := range tt.steps {
				var act ExportAction
				switch s.op {
				case "request-new":
					act = f.Request(false)
				case "request-exists":
					act = f.Request(true)
				case "yes":
					act = f.Answer(true)
				case "no":
					act = f.Answer(false)
				case "esc":
					act = f.Cancel()
				case "finish":
					f.Finish()
				}
				if act != s.wantAct || f.Phase() != s.wantPhase {
					t.Fatalf("step %d (%s): action=%v phase=%v, want action=%v phase=%v",
						i, s.op, act, f.Phase(), s.wantAct, s.wantPhase)
				}
			}
		})
	}
}

func TestExportFlowActive(t *testing.T) {
	var f ExportFlow
	if f.Active() {
		t.Error("待機中は Active ではない")
	}
	f.Request(true)
	if !f.Active() {
		t.Error("確認中は Active（Esc でアプリを終了しない）")
	}
}

func TestExportProgressText(t *testing.T) {
	if got, want := ExportProgressText(12, 300), "Exporting... 12 / 300 frames  (Esc: cancel)"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
