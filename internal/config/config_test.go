package config

import (
	"path/filepath"
	"testing"
)

func TestIsMacOSAppBundle(t *testing.T) {
	tests := []struct {
		dir  string
		want bool
	}{
		{"/Applications/SRTrain.app/Contents/MacOS", true},
		{"/Users/me/dist/SRTrain.app/Contents/MacOS", true},
		{"/Users/me/Downloads/SRTrain/MacOS", false},
		{"/Users/me/Downloads/SRTrain", false},
		{"/Applications/SRTrain/Contents/MacOS", false},
	}
	for _, tc := range tests {
		if got := isMacOSAppBundle(tc.dir); got != tc.want {
			t.Errorf("isMacOSAppBundle(%q) = %v, want %v", tc.dir, got, tc.want)
		}
	}
}

func TestPathsFromBaseDir(t *testing.T) {
	p := PathsFromBaseDir("/opt/SRTrain")
	if p.ConfigFile != filepath.Join("/opt/SRTrain", "config.json") {
		t.Errorf("unexpected ConfigFile: %s", p.ConfigFile)
	}
	if p.ModelsDir != filepath.Join("/opt/SRTrain", "models") {
		t.Errorf("unexpected ModelsDir: %s", p.ModelsDir)
	}
	if p.OutputDir != filepath.Join("/opt/SRTrain", "output") {
		t.Errorf("unexpected OutputDir: %s", p.OutputDir)
	}
	if p.BundledFFmpeg != filepath.Join("/opt/SRTrain", "ffmpeg") {
		t.Errorf("unexpected BundledFFmpeg: %s", p.BundledFFmpeg)
	}
}

func TestPathsFromDirs(t *testing.T) {
	res := "/Applications/SRTrain.app/Contents/Resources"
	data := "/Users/me/Library/Application Support/SRTrain"
	p := pathsFromDirs(res, data)
	if p.ConfigFile != filepath.Join(data, "config.json") {
		t.Errorf("unexpected ConfigFile: %s", p.ConfigFile)
	}
	if p.OutputDir != filepath.Join(data, "output") {
		t.Errorf("unexpected OutputDir: %s", p.OutputDir)
	}
	if p.ModelsDir != filepath.Join(res, "models") {
		t.Errorf("unexpected ModelsDir: %s", p.ModelsDir)
	}
	if p.BundledFFmpeg != filepath.Join(res, "ffmpeg") {
		t.Errorf("unexpected BundledFFmpeg: %s", p.BundledFFmpeg)
	}
}
