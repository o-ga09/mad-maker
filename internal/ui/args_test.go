package ui

import (
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    Args
		wantErr bool
	}{
		{"既定値", nil, Args{BeatsPerSwitch: 1}, false},
		{"すべて指定", []string{"-images", "/a", "-audio", "/b.mp3", "-bpm", "128.5", "-switch", "4", "-out", "/c.mp4"},
			Args{ImagesDir: "/a", AudioPath: "/b.mp3", BPM: 128.5, BeatsPerSwitch: 4, OutPath: "/c.mp4"}, false},
		{"switch 2", []string{"-switch", "2"}, Args{BeatsPerSwitch: 2}, false},
		{"switch が不正", []string{"-switch", "3"}, Args{}, true},
		{"bpm が小さすぎる", []string{"-bpm", "10"}, Args{}, true},
		{"bpm が大きすぎる", []string{"-bpm", "401"}, Args{}, true},
		{"知らない引数", []string{"-nope"}, Args{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(tt.args, io.Discard)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClipColorCycles(t *testing.T) {
	if ClipColor(0) != ClipColor(len(ClipColors)) || ClipColor(-1) != ClipColor(len(ClipColors)-1) {
		t.Error("画像クリップの色が循環しない")
	}
}

// 終了コードは旧 cmd/mad-maker（Ebitengine 版。flag.ExitOnError）に合わせる。
func TestExitCode(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantCode  int
		wantPrint bool
		wantUsage bool // flag が out に使い方を出している
	}{
		{"正常", nil, 0, false, false},
		{"-h は 0（使い方を出して終わる）", []string{"-h"}, 0, false, true},
		{"-help も 0", []string{"-help"}, 0, false, true},
		{"知らない引数は 2", []string{"-nope"}, 2, false, true},
		{"値の形式の誤りは 2", []string{"-bpm", "abc"}, 2, false, true},
		{"-switch が範囲外は 1（メッセージを出す）", []string{"-switch", "3"}, 1, true, false},
		{"-bpm が範囲外は 1", []string{"-bpm", "1000"}, 1, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			_, err := ParseArgs(tt.args, &out)
			code, show := ExitCode(err)
			if code != tt.wantCode || show != tt.wantPrint {
				t.Errorf("ExitCode = (%d, %v), want (%d, %v): %v", code, show, tt.wantCode, tt.wantPrint, err)
			}
			if got := strings.Contains(out.String(), "-images"); got != tt.wantUsage {
				t.Errorf("使い方の出力 = %v, want %v: %q", got, tt.wantUsage, out.String())
			}
		})
	}
	if !errors.Is(func() error { _, err := ParseArgs([]string{"-h"}, io.Discard); return err }(), flag.ErrHelp) {
		t.Error("-h は flag.ErrHelp を包む")
	}
}
