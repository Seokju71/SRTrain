<p align="center">
  <img src="packaging/macos/AppIcon.png" width="128" alt="SRTrain icon" />
</p>

# SRTrain

> 동영상을 태우면, 자막이 도착합니다.

동영상·오디오 파일을 드래그&드롭하면 음성 언어를 자동 감지해 해당 언어의 표준 `.srt` 자막을 오프라인으로 생성하는 데스크톱 앱입니다.

---

## 주요 기능

- **다국어 자동 감지**: 한국어(`ko`), 중국어 간체(`zh`), 일본어(`ja`), 영어(`en`), 광둥어(`yue`)
- **오프라인 로컬 처리**: 외부 API 전송 없이 `sherpa-onnx` + `SenseVoice-Small (int8)` + `Silero VAD`로 로컬에서 처리
- **드래그&드롭 및 순차 큐**: 다중 파일 드롭, 처리 중 추가 드롭 지원, 한 파일의 실패·취소가 나머지 큐에 영향을 주지 않음
- **자막 후처리 규칙 (7단계)**: 짧은 구간 병합, 긴 구간 분할, 최소/최대 표시 시간 보장, 최소 간격 유지, 언어별 2줄 줄바꿈(한/중/일 20자, 영 42자), 겹침 제거
- **안전한 SRT 출력**: 원본 옆에 UTF-8(BOM 없음) `.srt` 저장, 기존 파일 덮어쓰기 확인(모두 덮어쓰기 / 모두 건너뛰기), 쓰기 불가 폴더는 폴백 `output/` 폴더 사용
- **처리 스레드 선택 & 취소**: 물리 코어 기반 자동(상한 6) 및 `1 / 2 / 4 / 6` 선택, 처리 중 개별 파일 취소 및 임시 WAV 자동 정리

### 1차 범위 제외 항목
번역(추후 확장 지점만 확보: `Segment.Translated`), 자막 편집기, 화자 분리, 실시간 스트리밍 인식, 자막 번인, 모델 자동 다운로드

---

## 기술 스택 및 환경

| 항목 | 구성 |
|---|---|
| 언어 / GUI | Go (cgo) + Fyne v2.8.5 |
| ASR | `sherpa-onnx` (공식 Go 바인딩 v1.13.8) + SenseVoice-Small int8 (~228MB) |
| VAD | Silero VAD (`silero_vad.onnx`, ~629KB) |
| 미디어 추출 | `ffmpeg` / `ffprobe` (시스템 `PATH` → macOS 기본 경로 → 앱 내 번들 순서 탐색) |
| 지원 OS | macOS 12 (Monterey) / 13 (Ventura) Intel `x86_64`, Linux `x86_64` |

---

## 성능 참고 (벤치마크)

macOS 13.7.8 `x86_64` (물리 8코어), 일본어 오디오 10분 23초(148세그먼트) 측정 결과:

| 스레드 | 처리 시간 | RTF | 1시간 영상 환산 |
|---|---|---|---|
| 2 | 26.53초 | 0.043 | 약 2분 33초 |
| 4 | 19.04초 | 0.031 | 약 1분 50초 |
| 6 (자동 기본값) | 16.54초 | 0.027 | 약 1분 36초 |

---

## 프로젝트 구조

```text
cmd/
  srtrain/          Fyne GUI 앱 (진입점, 3영역 UI, 순차 큐 워커, 한글 폰트 테마)
  srtrain-cli/      CLI 검증 및 벤치마크 도구
internal/
  config/           경로 계산 (.app 번들 / 포터블 모드), config.json, 물리 코어 감지
  model/            필수 모델 파일 존재 검증
  media/            ffmpeg/ffprobe 탐색, 프로브, 16kHz mono PCM WAV 추출
  asr/              Silero VAD + SenseVoice 래퍼, WAV 스트리밍 로더, 태그/언어 파싱
  subtitle/         7단계 세그먼트 정리 규칙, 대표 언어 계산, UTF-8 SRT 출력/폴백
  pipeline/         전체 파이프라인 조율, 진행률/취소/덮어쓰기 콜백
packaging/macos/    Info.plist, AppIcon.png, AppIcon.icns
doc/                설계 스펙(SRTrain.md), 로드맵(ROADMAP.md), 핸드오프(HANDOFF.md)
```

---

## 외부 자산 준비 (빌드 전)

대용량 바이너리와 모델 파일은 `.gitignore`에 포함되어 저장소에 올라가지 않습니다. 빌드·실행 전에 아래 위치에 배치해 주세요.

- `lib/libsherpa-onnx-c-api.dylib`, `lib/libonnxruntime.dylib` (Linux: `.so`)
- `models/silero_vad.onnx`
- `models/sense-voice/model.int8.onnx`, `models/sense-voice/tokens.txt`
- `ffmpeg`, `ffprobe` (시스템에 설치되어 있지 않은 경우 프로젝트 루트에 배치)

---

## 빌드 및 패키징

```bash
# 단위 테스트
make test

# CLI / GUI 빌드
make cli
make gui

# 포터블 폴더 패키징 (dist/SRTrain/)
make package

# macOS 앱 번들 생성 (dist/SRTrain.app)
make app

# macOS 설치용 DMG 생성 (dist/SRTrain.dmg)
make dmg
```

### CLI 사용 예시

```bash
./srtrain-cli -threads 6 input.mkv
```

---

## macOS 설치 안내

1. `dist/SRTrain.dmg`를 열고 `SRTrain.app`을 `Applications` 폴더로 드래그합니다.
2. 코드 서명이 없는 개인용 앱이므로, 다른 Mac에서 처음 실행이 차단되면 터미널에서 격리 속성을 한 번 해제해 주세요:
   ```bash
   xattr -cr /Applications/SRTrain.app
   ```
3. `.app` 번들로 실행할 때 사용자 설정(`config.json`)과 폴백 출력(`output/`)은 `~/Library/Application Support/SRTrain/`에 저장됩니다.

---

## 문서

- 설계 스펙: [doc/SRTrain.md](doc/SRTrain.md)
- 개발 로드맵: [doc/ROADMAP.md](doc/ROADMAP.md)
- 작업 핸드오프: [doc/HANDOFF.md](doc/HANDOFF.md)
