package asr

import "testing"

func TestParseSenseVoiceResult(t *testing.T) {
	tests := []struct {
		name     string
		rawText  string
		rawLang  string
		wantText string
		wantLang string
	}{
		{
			name:     "direct lang field with clean text",
			rawText:  "안녕하세요 반갑습니다.",
			rawLang:  "<|ko|>",
			wantText: "안녕하세요 반갑습니다.",
			wantLang: "ko",
		},
		{
			name:     "plain lang code",
			rawText:  "Hello world!",
			rawLang:  "en",
			wantText: "Hello world!",
			wantLang: "en",
		},
		{
			name:     "tags embedded in text",
			rawText:  "<|ja|><|NEUTRAL|><|Speech|><|withitn|>こんにちは世界。",
			rawLang:  "",
			wantText: "こんにちは世界。",
			wantLang: "ja",
		},
		{
			name:     "only tags yields empty text",
			rawText:  "<|nospeech|><|BGM|>",
			rawLang:  "",
			wantText: "",
			wantLang: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotLang := parseSenseVoiceResult(tc.rawText, tc.rawLang)
			if gotText != tc.wantText || gotLang != tc.wantLang {
				t.Errorf("got (%q, %q), want (%q, %q)", gotText, gotLang, tc.wantText, tc.wantLang)
			}
		})
	}
}
