package subtitle

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Segment is the core subtitle unit shared across pipeline, ASR, and SRT output.
type Segment struct {
	Start, End time.Duration
	Text       string
	Lang       string // "ko", "zh", "ja", "en", "yue"
	// Extension point (Phase 2+): Translated string
}

// Rules configures the 7-step segment normalization pipeline (spec section 6).
type Rules struct {
	ShortThreshold    time.Duration
	MergeMaxGap       time.Duration
	SplitMaxDuration  time.Duration
	MinDuration       time.Duration
	MaxDuration       time.Duration
	MinGap            time.Duration
	MaxLineCharsCJK   int
	MaxLineCharsLatin int
}

// DefaultRules returns the initial rule values specified in section 6 of the spec.
func DefaultRules() Rules {
	return Rules{
		ShortThreshold:    800 * time.Millisecond,
		MergeMaxGap:       300 * time.Millisecond,
		SplitMaxDuration:  6 * time.Second,
		MinDuration:       1000 * time.Millisecond,
		MaxDuration:       7 * time.Second,
		MinGap:            80 * time.Millisecond,
		MaxLineCharsCJK:   20,
		MaxLineCharsLatin: 42,
	}
}

// Normalize applies the 7-step cleanup rules to raw ASR segments.
func Normalize(input []Segment, r Rules) []Segment {
	// Filter empty segments and clone.
	segs := make([]Segment, 0, len(input))
	for _, s := range input {
		text := cleanWhitespace(s.Text)
		if text == "" {
			continue
		}
		if s.End < s.Start {
			s.End = s.Start
		}
		s.Text = text
		segs = append(segs, s)
	}
	if len(segs) == 0 {
		return nil
	}

	sort.SliceStable(segs, func(i, j int) bool {
		return segs[i].Start < segs[j].Start
	})

	// 1. Short segment merge
	segs = mergeShortSegments(segs, r)
	// 2. Long segment split
	segs = splitLongSegments(segs, r)
	// 3. Minimum display duration
	ensureMinDuration(segs, r)
	// 4. Maximum display duration
	clampMaxDuration(segs, r)
	// 5. Minimum gap between segments
	enforceMinGap(segs, r)
	// 6. Line wrapping (max 2 lines)
	for i := range segs {
		segs[i].Text = wrapText(segs[i].Text, segs[i].Lang, r)
	}
	// 7. Overlap removal (final guard)
	enforceMinGap(segs, r)

	return segs
}

// DominantLang returns the language with the largest total speaking duration.
func DominantLang(segs []Segment) string {
	totals := make(map[string]time.Duration)
	for _, s := range segs {
		if s.Lang == "" {
			continue
		}
		d := s.End - s.Start
		if d <= 0 {
			d = time.Millisecond
		}
		totals[s.Lang] += d
	}
	var bestLang string
	var bestDur time.Duration
	for lang, dur := range totals {
		if dur > bestDur || (dur == bestDur && lang < bestLang) {
			bestLang = lang
			bestDur = dur
		}
	}
	return bestLang
}

func mergeShortSegments(segs []Segment, r Rules) []Segment {
	if len(segs) <= 1 || r.ShortThreshold <= 0 {
		return segs
	}

	out := make([]Segment, len(segs))
	copy(out, segs)

	i := 0
	for i < len(out) {
		dur := out[i].End - out[i].Start
		if dur >= r.ShortThreshold {
			i++
			continue
		}

		canPrev := i > 0 && (out[i].Start-out[i-1].End) <= r.MergeMaxGap
		canNext := i+1 < len(out) && (out[i+1].Start-out[i].End) <= r.MergeMaxGap

		if !canPrev && !canNext {
			i++
			continue
		}

		mergeWithPrev := false
		if canPrev && canNext {
			prevGap := out[i].Start - out[i-1].End
			nextGap := out[i+1].Start - out[i].End
			mergeWithPrev = prevGap <= nextGap
		} else {
			mergeWithPrev = canPrev
		}

		if mergeWithPrev {
			prev := out[i-1]
			cur := out[i]
			prev.End = maxDuration(prev.End, cur.End)
			prev.Text = joinTexts(prev.Text, cur.Text, prev.Lang)
			if prev.Lang == "" {
				prev.Lang = cur.Lang
			}
			out[i-1] = prev
			out = append(out[:i], out[i+1:]...)
			// Re-check merged previous segment if needed.
			if i > 0 {
				i--
			}
		} else {
			cur := out[i]
			next := out[i+1]
			next.Start = minDuration(cur.Start, next.Start)
			next.Text = joinTexts(cur.Text, next.Text, next.Lang)
			if next.Lang == "" {
				next.Lang = cur.Lang
			}
			out[i] = next
			out = append(out[:i+1], out[i+2:]...)
		}
	}

	return out
}

func splitLongSegments(segs []Segment, r Rules) []Segment {
	if r.SplitMaxDuration <= 0 {
		return segs
	}

	out := make([]Segment, 0, len(segs))
	for _, s := range segs {
		if s.End-s.Start <= r.SplitMaxDuration {
			out = append(out, s)
			continue
		}
		out = append(out, splitSegment(s, r.SplitMaxDuration)...)
	}
	return out
}

func splitSegment(s Segment, maxDur time.Duration) []Segment {
	sentences := splitBySentencePunct(s.Text)
	parts := make([]Segment, 0, len(sentences))

	if len(sentences) > 1 {
		allocated := allocateByRuneCount(s, sentences)
		for _, p := range allocated {
			if p.End-p.Start > maxDur {
				parts = append(parts, splitByCount(p, maxDur)...)
			} else {
				parts = append(parts, p)
			}
		}
		return parts
	}

	return splitByCount(s, maxDur)
}

func splitBySentencePunct(text string) []string {
	runes := []rune(text)
	var parts []string
	start := 0
	for i, ch := range runes {
		if isSentenceEnd(ch) {
			// Consume consecutive sentence punctuation (e.g. "?!", "...").
			if i+1 < len(runes) && isSentenceEnd(runes[i+1]) {
				continue
			}
			chunk := strings.TrimSpace(string(runes[start : i+1]))
			if chunk != "" {
				parts = append(parts, chunk)
			}
			start = i + 1
		}
	}
	if start < len(runes) {
		rem := strings.TrimSpace(string(runes[start:]))
		if rem != "" {
			parts = append(parts, rem)
		}
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func splitByCount(s Segment, maxDur time.Duration) []Segment {
	dur := s.End - s.Start
	if dur <= maxDur {
		return []Segment{s}
	}

	n := int(math.Ceil(float64(dur) / float64(maxDur)))
	if n < 2 {
		return []Segment{s}
	}

	runes := []rune(s.Text)
	if len(runes) < n {
		// Too few characters to split meaningfully; leave for maxDuration clamp.
		return []Segment{s}
	}

	chunks := make([]string, 0, n)
	curStart := 0
	for k := 1; k < n; k++ {
		target := (len(runes) * k) / n
		cut := findBestSplitPoint(runes, curStart+1, len(runes)-1, target)
		chunk := strings.TrimSpace(string(runes[curStart:cut]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		curStart = cut
	}
	if curStart < len(runes) {
		rem := strings.TrimSpace(string(runes[curStart:]))
		if rem != "" {
			chunks = append(chunks, rem)
		}
	}

	if len(chunks) <= 1 {
		return []Segment{s}
	}
	return allocateByRuneCount(s, chunks)
}

func allocateByRuneCount(s Segment, texts []string) []Segment {
	totalRunes := 0
	counts := make([]int, len(texts))
	for i, t := range texts {
		c := len([]rune(t))
		if c < 1 {
			c = 1
		}
		counts[i] = c
		totalRunes += c
	}

	totalDur := s.End - s.Start
	cur := s.Start
	out := make([]Segment, 0, len(texts))
	for i, t := range texts {
		var end time.Duration
		if i == len(texts)-1 {
			end = s.End
		} else {
			portion := time.Duration(float64(totalDur) * (float64(counts[i]) / float64(totalRunes)))
			end = cur + portion
		}
		out = append(out, Segment{
			Start: cur,
			End:   end,
			Text:  t,
			Lang:  s.Lang,
		})
		cur = end
	}
	return out
}

func ensureMinDuration(segs []Segment, r Rules) {
	if r.MinDuration <= 0 {
		return
	}
	for i := range segs {
		if segs[i].End-segs[i].Start >= r.MinDuration {
			continue
		}
		desired := segs[i].Start + r.MinDuration
		if i+1 < len(segs) {
			limit := segs[i+1].Start - r.MinGap
			if desired > limit {
				desired = limit
			}
		}
		if desired > segs[i].End {
			segs[i].End = desired
		}
	}
}

func clampMaxDuration(segs []Segment, r Rules) {
	if r.MaxDuration <= 0 {
		return
	}
	for i := range segs {
		if segs[i].End-segs[i].Start > r.MaxDuration {
			segs[i].End = segs[i].Start + r.MaxDuration
		}
	}
}

func enforceMinGap(segs []Segment, r Rules) {
	if len(segs) <= 1 {
		return
	}
	for i := 0; i < len(segs)-1; i++ {
		maxEnd := segs[i+1].Start - r.MinGap
		if segs[i].End > maxEnd {
			if maxEnd < segs[i].Start {
				segs[i].End = segs[i].Start
			} else {
				segs[i].End = maxEnd
			}
		}
	}
}

// wrapText splits a single line into at most 2 lines when it exceeds max chars.
// Heuristic (spec 6.6): nearest space to middle -> punctuation/comma -> forced middle split.
func wrapText(text, lang string, r Rules) string {
	maxChars := r.MaxLineCharsCJK
	if isLatinLang(lang, text) {
		maxChars = r.MaxLineCharsLatin
	}
	if maxChars <= 0 {
		return text
	}

	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}

	mid := len(runes) / 2
	cut := findBestSplitPoint(runes, 1, len(runes)-1, mid)

	line1 := strings.TrimSpace(string(runes[:cut]))
	line2 := strings.TrimSpace(string(runes[cut:]))
	if line1 == "" || line2 == "" {
		return text
	}
	return line1 + "\n" + line2
}

// findBestSplitPoint searches [minIdx, maxIdx] for the best cut index near target:
// 1. Space closest to target
// 2. Punctuation/comma closest to target (cut right after punctuation)
// 3. Forced cut at target
func findBestSplitPoint(runes []rune, minIdx, maxIdx, target int) int {
	if target < minIdx {
		target = minIdx
	}
	if target > maxIdx {
		target = maxIdx
	}

	// 1. Space closest to target
	bestSpace := -1
	bestSpaceDist := len(runes) + 1
	for i := minIdx; i <= maxIdx; i++ {
		if unicode.IsSpace(runes[i]) {
			d := absInt(i - target)
			if d < bestSpaceDist {
				bestSpaceDist = d
				bestSpace = i
			}
		}
	}
	if bestSpace != -1 {
		return bestSpace
	}

	// 2. Punctuation / comma closest to target (break after punctuation)
	bestPunct := -1
	bestPunctDist := len(runes) + 1
	for i := minIdx; i <= maxIdx; i++ {
		if isBreakPunct(runes[i-1]) {
			d := absInt(i - target)
			if d < bestPunctDist {
				bestPunctDist = d
				bestPunct = i
			}
		}
	}
	if bestPunct != -1 {
		return bestPunct
	}

	// 3. Forced split at target
	return target
}

func isSentenceEnd(r rune) bool {
	switch r {
	case '.', '?', '!', '。', '？', '！':
		return true
	}
	return false
}

func isBreakPunct(r rune) bool {
	switch r {
	case ',', '，', '、', '.', '。', '?', '？', '!', '！', ';', '；', ':', '：':
		return true
	}
	return false
}

func isLatinLang(lang, text string) bool {
	if lang == "en" {
		return true
	}
	if lang == "ko" || lang == "zh" || lang == "ja" || lang == "yue" {
		return false
	}
	// Fallback when lang is empty: treat as Latin if mostly ASCII.
	ascii := 0
	total := 0
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		total++
		if r < 128 {
			ascii++
		}
	}
	return total > 0 && ascii*2 >= total
}

func joinTexts(a, b, lang string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if lang == "zh" || lang == "ja" || lang == "yue" {
		return a + b
	}
	return a + " " + b
}

func cleanWhitespace(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}
