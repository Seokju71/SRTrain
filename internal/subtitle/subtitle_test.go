package subtitle

import (
	"strings"
	"testing"
	"time"
)

func TestNormalize_MergeShortSegments(t *testing.T) {
	r := DefaultRules()
	in := []Segment{
		{Start: 0, End: 500 * time.Millisecond, Text: "안녕", Lang: "ko"},
		{Start: 700 * time.Millisecond, End: 2500 * time.Millisecond, Text: "하세요", Lang: "ko"},
	}

	got := Normalize(in, r)
	if len(got) != 1 {
		t.Fatalf("expected 1 merged segment, got %d: %+v", len(got), got)
	}
	if got[0].Text != "안녕 하세요" {
		t.Errorf("unexpected text: %q", got[0].Text)
	}
	if got[0].Start != 0 || got[0].End != 2500*time.Millisecond {
		t.Errorf("unexpected range: %v - %v", got[0].Start, got[0].End)
	}
}

func TestNormalize_SplitLongSegmentByPunctuation(t *testing.T) {
	r := DefaultRules()
	in := []Segment{
		{
			Start: 0,
			End:   9 * time.Second,
			Text:  "첫 번째 문장입니다. 두 번째 문장입니다.",
			Lang:  "ko",
		},
	}

	got := Normalize(in, r)
	if len(got) != 2 {
		t.Fatalf("expected 2 split segments, got %d: %+v", len(got), got)
	}
	if got[0].Text != "첫 번째 문장입니다." || got[1].Text != "두 번째 문장입니다." {
		t.Errorf("unexpected split texts: %q | %q", got[0].Text, got[1].Text)
	}
	if got[1].Start-got[0].End < r.MinGap {
		t.Errorf("expected min gap %v, got %v", r.MinGap, got[1].Start-got[0].End)
	}
}

func TestNormalize_MinAndMaxDurationAndOverlap(t *testing.T) {
	r := DefaultRules()
	in := []Segment{
		// Short segment far from next -> should extend to 1.0s
		{Start: 0, End: 400 * time.Millisecond, Text: "짧음", Lang: "ko"},
		// Next segment far away
		{Start: 3 * time.Second, End: 4 * time.Second, Text: "다음", Lang: "ko"},
		// Overlapping segment
		{Start: 3500 * time.Millisecond, End: 5 * time.Second, Text: "겹침", Lang: "ko"},
	}

	got := Normalize(in, r)
	if len(got) != 3 {
		t.Fatalf("expected 3 segments, got %d", len(got))
	}
	if got[0].End-got[0].Start != 1*time.Second {
		t.Errorf("expected min duration 1s, got %v", got[0].End-got[0].Start)
	}
	if got[1].End > got[2].Start-r.MinGap {
		t.Errorf("overlap not removed: seg1.End=%v, seg2.Start=%v", got[1].End, got[2].Start)
	}
}

func TestNormalize_WrapTextCJKAndEnglish(t *testing.T) {
	r := DefaultRules()
	in := []Segment{
		{
			Start: 0,
			End:   3 * time.Second,
			Text:  "이 문장은 스무 글자를 훨씬 넘는 아주 긴 한국어 자막입니다",
			Lang:  "ko",
		},
		{
			Start: 4 * time.Second,
			End:   7 * time.Second,
			Text:  "This is a very long English subtitle line that definitely exceeds forty two characters",
			Lang:  "en",
		},
	}

	got := Normalize(in, r)
	for i, s := range got {
		lines := strings.Split(s.Text, "\n")
		if len(lines) != 2 {
			t.Errorf("seg %d expected 2 lines, got %d: %q", i, len(lines), s.Text)
		}
	}
}

func TestFormatSRT(t *testing.T) {
	segs := []Segment{
		{
			Start: 1250 * time.Millisecond,
			End:   3500 * time.Millisecond,
			Text:  "Hello world",
			Lang:  "en",
		},
	}
	out := FormatSRT(segs)
	want := "1\n00:00:01,250 --> 00:00:03,500\nHello world\n\n"
	if out != want {
		t.Errorf("FormatSRT mismatch:\ngot:\n%q\nwant:\n%q", out, want)
	}
}

func TestDominantLang(t *testing.T) {
	segs := []Segment{
		{Start: 0, End: 1 * time.Second, Lang: "en"},
		{Start: 1 * time.Second, End: 5 * time.Second, Lang: "ja"},
		{Start: 5 * time.Second, End: 6 * time.Second, Lang: "en"},
	}
	if got := DominantLang(segs); got != "ja" {
		t.Errorf("expected dominant lang ja, got %q", got)
	}
}
