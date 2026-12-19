package asr

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// pcm16WAVReader streams 16-bit mono PCM WAV samples as float32 in [-1, 1].
type pcm16WAVReader struct {
	file         *os.File
	sampleRate   int
	channels     int
	bitsPerSamp  int
	dataBytes    int64
	bytesRead    int64
	totalSamples int64
}

func openPCM16WAV(path string) (*pcm16WAVReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	var riffHeader [12]byte
	if _, err := io.ReadFull(f, riffHeader[:]); err != nil {
		f.Close()
		return nil, fmt.Errorf("WAV 헤더 읽기 실패: %w", err)
	}
	if string(riffHeader[0:4]) != "RIFF" || string(riffHeader[8:12]) != "WAVE" {
		f.Close()
		return nil, fmt.Errorf("유효한 WAV 파일이 아닙니다")
	}

	r := &pcm16WAVReader{file: f}
	foundFmt := false
	foundData := false

	for !foundData {
		var chunkHdr [8]byte
		if _, err := io.ReadFull(f, chunkHdr[:]); err != nil {
			f.Close()
			return nil, fmt.Errorf("WAV 청크 읽기 실패: %w", err)
		}
		chunkID := string(chunkHdr[0:4])
		chunkSize := int64(binary.LittleEndian.Uint32(chunkHdr[4:8]))

		switch chunkID {
		case "fmt ":
			if chunkSize < 16 {
				f.Close()
				return nil, fmt.Errorf("WAV fmt 청크 크기가 너무 작습니다: %d", chunkSize)
			}
			buf := make([]byte, chunkSize)
			if _, err := io.ReadFull(f, buf); err != nil {
				f.Close()
				return nil, fmt.Errorf("WAV fmt 청크 읽기 실패: %w", err)
			}
			audioFormat := binary.LittleEndian.Uint16(buf[0:2])
			if audioFormat != 1 {
				f.Close()
				return nil, fmt.Errorf("지원하지 않는 WAV 포맷입니다 (PCM만 지원, got %d)", audioFormat)
			}
			r.channels = int(binary.LittleEndian.Uint16(buf[2:4]))
			r.sampleRate = int(binary.LittleEndian.Uint32(buf[4:8]))
			r.bitsPerSamp = int(binary.LittleEndian.Uint16(buf[14:16]))
			if r.channels != 1 || r.bitsPerSamp != 16 {
				f.Close()
				return nil, fmt.Errorf("16-bit mono WAV가 필요합니다 (got %dch, %d-bit)", r.channels, r.bitsPerSamp)
			}
			foundFmt = true
		case "data":
			if !foundFmt {
				f.Close()
				return nil, fmt.Errorf("WAV fmt 청크가 data 청크보다 먼저 와야 합니다")
			}
			r.dataBytes = chunkSize
			r.totalSamples = chunkSize / 2
			foundData = true
		default:
			// Skip unknown chunk (pad byte if odd size).
			skip := chunkSize
			if skip%2 == 1 {
				skip++
			}
			if _, err := f.Seek(skip, io.SeekCurrent); err != nil {
				f.Close()
				return nil, fmt.Errorf("WAV 청크 건너뛰기 실패: %w", err)
			}
		}
	}

	return r, nil
}

func (r *pcm16WAVReader) Close() error {
	if r.file == nil {
		return nil
	}
	return r.file.Close()
}

// ReadSamples reads up to len(dst) float32 samples into dst.
// Returns the number of samples read and io.EOF when finished.
func (r *pcm16WAVReader) ReadSamples(dst []float32, rawBuf []byte) (int, error) {
	remBytes := r.dataBytes - r.bytesRead
	if remBytes <= 0 {
		return 0, io.EOF
	}
	wantBytes := int64(len(dst) * 2)
	if wantBytes > remBytes {
		wantBytes = remBytes
	}
	if int64(len(rawBuf)) < wantBytes {
		wantBytes = int64(len(rawBuf))
	}
	// Ensure even byte count for int16 alignment.
	wantBytes &^= 1
	if wantBytes == 0 {
		return 0, io.EOF
	}

	n, err := io.ReadFull(r.file, rawBuf[:wantBytes])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return 0, err
	}
	n &^= 1
	r.bytesRead += int64(n)

	samples := n / 2
	for i := 0; i < samples; i++ {
		v := int16(binary.LittleEndian.Uint16(rawBuf[i*2 : i*2+2]))
		dst[i] = float32(v) / 32768.0
	}
	if samples == 0 {
		return 0, io.EOF
	}
	return samples, nil
}
