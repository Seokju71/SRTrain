package asr

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"

	"srtrain/internal/config"
	"srtrain/internal/subtitle"
)

const (
	SampleRate = 16000
	WindowSize = 512

	// Spec 5.2 VAD initial parameters (separated as constants for easy tuning)
	DefaultVADThreshold          float32 = 0.5
	DefaultVADMinSilenceDuration float32 = 0.5
	DefaultVADMinSpeechDuration  float32 = 0.25
	DefaultVADMaxSpeechDuration  float32 = 15.0
	DefaultVADBufferSeconds      float32 = 60.0
)

// VADParams holds tunable Silero VAD settings.
type VADParams struct {
	Threshold          float32
	MinSilenceDuration float32
	MinSpeechDuration  float32
	MaxSpeechDuration  float32
	WindowSize         int
	BufferSeconds      float32
}

// DefaultVADParams returns the initial VAD parameters defined in spec 5.2.
func DefaultVADParams() VADParams {
	return VADParams{
		Threshold:          DefaultVADThreshold,
		MinSilenceDuration: DefaultVADMinSilenceDuration,
		MinSpeechDuration:  DefaultVADMinSpeechDuration,
		MaxSpeechDuration:  DefaultVADMaxSpeechDuration,
		WindowSize:         WindowSize,
		BufferSeconds:      DefaultVADBufferSeconds,
	}
}

// ProgressFunc reports audio time processed so far out of total audio duration.
type ProgressFunc func(processed, total time.Duration)

// TranscribeWAV runs Silero VAD + SenseVoice offline decoding on a 16kHz mono PCM WAV file.
// The recognizer and VAD instances are created at start and freed on return (spec 5.3).
func TranscribeWAV(
	ctx context.Context,
	paths config.Paths,
	wavPath string,
	threads int,
	vadParams VADParams,
	onProgress ProgressFunc,
) ([]subtitle.Segment, error) {
	if threads <= 0 {
		threads = 1
	}

	wav, err := openPCM16WAV(wavPath)
	if err != nil {
		return nil, err
	}
	defer wav.Close()

	if wav.sampleRate != SampleRate {
		return nil, fmt.Errorf("16kHz WAV가 필요합니다 (got %dHz)", wav.sampleRate)
	}

	totalDur := time.Duration(float64(wav.totalSamples) / float64(SampleRate) * float64(time.Second))

	vadCfg := sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              paths.SileroVADModel,
			Threshold:          vadParams.Threshold,
			MinSilenceDuration: vadParams.MinSilenceDuration,
			MinSpeechDuration:  vadParams.MinSpeechDuration,
			WindowSize:         vadParams.WindowSize,
			MaxSpeechDuration:  vadParams.MaxSpeechDuration,
		},
		SampleRate: SampleRate,
		NumThreads: 1,
		Provider:   "cpu",
		Debug:      0,
	}
	vad := sherpa.NewVoiceActivityDetector(&vadCfg, vadParams.BufferSeconds)
	if vad == nil {
		return nil, fmt.Errorf("Silero VAD 초기화 실패: %s", paths.SileroVADModel)
	}
	defer sherpa.DeleteVoiceActivityDetector(vad)

	recCfg := sherpa.OfflineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{
			SampleRate: SampleRate,
			FeatureDim: 80,
		},
		ModelConfig: sherpa.OfflineModelConfig{
			SenseVoice: sherpa.OfflineSenseVoiceModelConfig{
				Model:                       paths.SenseVoiceModel,
				Language:                    "", // auto-detect
				UseInverseTextNormalization: 1,  // ITN enabled
			},
			Tokens:     paths.SenseVoiceTokens,
			NumThreads: threads,
			Provider:   "cpu",
			Debug:      0,
		},
		DecodingMethod: "greedy_search",
	}
	recognizer := sherpa.NewOfflineRecognizer(&recCfg)
	if recognizer == nil {
		return nil, fmt.Errorf("SenseVoice 인식기 초기화 실패: %s", paths.SenseVoiceModel)
	}
	defer sherpa.DeleteOfflineRecognizer(recognizer)

	var segments []subtitle.Segment

	decodeAvailable := func() error {
		for !vad.IsEmpty() {
			if err := ctx.Err(); err != nil {
				return err
			}
			speech := vad.Front()
			vad.Pop()

			if len(speech.Samples) == 0 {
				continue
			}

			stream := sherpa.NewOfflineStream(recognizer)
			stream.AcceptWaveform(SampleRate, speech.Samples)
			recognizer.Decode(stream)
			res := stream.GetResult()
			sherpa.DeleteOfflineStream(stream)

			if res == nil {
				continue
			}

			text, lang := parseSenseVoiceResult(res.Text, res.Lang)
			if text == "" {
				continue
			}

			startDur := samplesToDuration(speech.Start, SampleRate)
			endDur := samplesToDuration(speech.Start+len(speech.Samples), SampleRate)
			segments = append(segments, subtitle.Segment{
				Start: startDur,
				End:   endDur,
				Text:  text,
				Lang:  lang,
			})

			if onProgress != nil {
				onProgress(endDur, totalDur)
			}
		}
		return nil
	}

	window := make([]float32, vadParams.WindowSize)
	rawBuf := make([]byte, vadParams.WindowSize*2)
	var samplesFed int64
	lastProgressReport := time.Now()

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		n, err := wav.ReadSamples(window, rawBuf)
		if n > 0 {
			vad.AcceptWaveform(window[:n])
			samplesFed += int64(n)

			if err := decodeAvailable(); err != nil {
				return nil, err
			}

			if onProgress != nil && time.Since(lastProgressReport) >= 200*time.Millisecond {
				fedDur := samplesToDuration(int(samplesFed), SampleRate)
				if fedDur > totalDur {
					fedDur = totalDur
				}
				onProgress(fedDur, totalDur)
				lastProgressReport = time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("WAV 읽기 실패: %w", err)
		}
	}

	vad.Flush()
	if err := decodeAvailable(); err != nil {
		return nil, err
	}

	if onProgress != nil {
		onProgress(totalDur, totalDur)
	}

	return segments, nil
}

var (
	specialTagRe = regexp.MustCompile(`<\|[^|]*\|>`)
	langTagRe    = regexp.MustCompile(`<\|(ko|zh|ja|en|yue)\|>`)
)

// parseSenseVoiceResult cleans SenseVoice special tags and normalizes the language code.
func parseSenseVoiceResult(rawText, rawLang string) (text string, lang string) {
	lang = normalizeLang(rawLang)
	if lang == "" {
		if m := langTagRe.FindStringSubmatch(rawText); len(m) == 2 {
			lang = m[1]
		}
	}

	cleaned := specialTagRe.ReplaceAllString(rawText, "")
	cleaned = strings.TrimSpace(cleaned)
	return cleaned, lang
}

func normalizeLang(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "<|")
	s = strings.TrimSuffix(s, "|>")
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "ko", "zh", "ja", "en", "yue":
		return s
	default:
		return ""
	}
}

func samplesToDuration(samples, sampleRate int) time.Duration {
	if samples <= 0 || sampleRate <= 0 {
		return 0
	}
	return time.Duration(float64(samples) / float64(sampleRate) * float64(time.Second))
}
