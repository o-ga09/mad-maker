package ui

import (
	"io"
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
