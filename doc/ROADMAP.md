# SRTrain 개발 로드맵

> 기준 스펙: [srtrain.md](file:///Users/seokju/Downloads/srtrain.md)  
> "동영상을 태우면, 자막이 도착합니다."

## 현재 환경 점검 결과 (2026-12-18)

| 항목 | 현재 머신 상태 | 스펙 요구사항 | 비고 |
|---|---|---|---|
| OS / Arch | macOS 13.7.8 (Ventura) / `x86_64` | macOS 12/13 Intel, Linux x86_64 | 기준 머신 일치 (`MACOSX_DEPLOYMENT_TARGET=12.0` 적용 예정) |
| CPU | 물리 8코어 | 8코어 (스레드 상한 6) | 일치 |
| Go | `go1.27.4` (`/usr/local/bin/go`) | **1.25 ~ 1.26 동결** (`GOTOOLCHAIN=local`) | Go 1.27.4 사용 확정. `MACOSX_DEPLOYMENT_TARGET=12.0`으로 바이너리 `minos 12.0` 설정 확인 (단, `go.o`는 13.0 타깃 경고 발생 — Phase 4에서 Monterey 실기 테스트 필요) |
| ffmpeg / ffprobe | `./ffmpeg`, `./ffprobe` (9.1, `minos 12.0`) | 시스템 우선, 없으면 앱 폴더 복사본 | 프로젝트 폴더에 정적 바이너리 배치 완료 |
| 모델 / 라이브러리 | 배치 완료 | `libsherpa-onnx-c-api.dylib`, `libonnxruntime.dylib`, `sense-voice`, `silero_vad.onnx` | `lib/` (`@rpath`, `minos 10.15`), `models/` 배치 완료 |

---

## 단계별 로드맵

### Phase 0. 환경 준비 및 프로젝트 스캐폴딩 ✅
개발과 빌드를 위한 기반 구조와 외부 바이너리/모델/라이브러리를 준비한다.

- [x] **Go 버전 및 툴체인 확정**: 현재 Go 1.27.4 + `GOTOOLCHAIN=local` + `MACOSX_DEPLOYMENT_TARGET=12.0` 설정
- [x] **프로젝트 초기화**: `go.mod` 생성 및 스펙 4장 기준 디렉토리 구조 생성
  - `cmd/srtrain/`, `cmd/srtrain-cli/`
  - `internal/pipeline/`, `internal/media/`, `internal/asr/`, `internal/subtitle/`, `internal/config/`, `internal/model/`
- [x] **외부 자산 준비**:
  - `lib/`: `libsherpa-onnx-c-api.dylib`, `libonnxruntime.dylib` 배치 (`@rpath` 정상, `minos 10.15`)
  - `models/`: `sense-voice/model.int8.onnx` (228MB), `sense-voice/tokens.txt`, `silero_vad.onnx` (629KB) 배치
  - `ffmpeg`, `ffprobe` (9.1 정적 바이너리, `minos 12.0`) 프로젝트 폴더 배치
- [x] **빌드 스크립트(`Makefile`) 초안**: `MACOSX_DEPLOYMENT_TARGET=12.0`, `-Wl,-rpath,@executable_path/lib` 포함 및 `srtrain-cli` 스모크 테스트 성공

**완료 기준**: `sherpa-onnx-go` 링크가 포함된 최소 Go 바이너리가 빌드 및 실행된다.

---

### Phase 1. 코어 파이프라인 구현 및 CLI 검증 (스펙 12장-1) ✅
GUI 없이 파일 경로를 인자로 받아 SRT를 생성하는 CLI로 인식 품질·언어 감지·타이밍을 먼저 검증한다.

- [x] **`internal/config`**:
  - `os.Executable()` 기준 경로 계산 (`config.json`, `models/`, `output/`, 내장 `ffmpeg`/`ffprobe`)
  - `config.json` 로드/저장 (`{"threads": 0}` 기본 생성)
  - 물리 코어 감지 (`sysctl -n hw.physicalcpu` / `/proc/cpuinfo`) 및 자동 스레드 수 계산
- [x] **`internal/model`**:
  - 필수 모델 파일 존재 여부 검증 및 누락 목록 반환
- [x] **`internal/media`**:
  - `ffmpeg`/`ffprobe` 탐색 (`LookPath` → `/usr/local/bin`, `/opt/homebrew/bin` → `<exe_dir>`)
  - `ffprobe`로 전체 길이 및 오디오 스트림 존재 확인
  - `ffmpeg -y -i <input> -vn -ac 1 -ar 16000 -f wav <tmp.wav>` 추출 및 임시 파일 정리
- [x] **`internal/asr`**:
  - Silero VAD (`threshold=0.5`, `min_silence=0.5s`, `min_speech=0.25s`, `max_speech=15s`, 상수 분리)
  - SenseVoice-Small int8 (`language="auto"`, ITN 활성화)
  - `sherpa-onnx` Go 바인딩 결과(`OfflineRecognizerResult.Lang`) 직접 사용 + `<|...|>` 태그 정규식 정제 구현
  - 감정/이벤트 태그 제거, 빈 텍스트 필터링, 파일 단위 인식기 생성/해제, 16kHz PCM WAV 스트리밍 로더
- [x] **`internal/subtitle`**:
  - 핵심 `Segment` 구조체 (`Start`, `End`, `Text`, `Lang` + 향후 `Translated` 확장 지점)
  - 6장 세그먼트 정리 규칙 7단계 구현 (수치는 설정 구조체로 분리) + 단위 테스트 통과
  - 표준 SRT (UTF-8 BOM 없음) 생성 및 출력 폴백(`output/`) 로직
- [x] **`internal/pipeline`**:
  - 전체 파이프라인 조율, 진행률 콜백(처리 오디오 시간 / 전체 길이), `context` 기반 취소 및 임시 파일 정리
- [x] **검증용 CLI (`cmd/srtrain-cli`)**:
  - 한(`ko`)/영(`en`)/일(`ja`)/중(`zh`) 4개 언어 샘플로 언어 자동 감지, 태그 제거, 2줄 줄바꿈, SRT 출력 검증 완료

**완료 기준**: 한/중/일/영 영상 각 1개 이상에서 언어 자동 감지가 정확하고, 생성된 SRT가 영상과 싱크가 맞는다.

---

### Phase 2. 스레드 벤치마크 및 파라미터 튜닝 (스펙 12장-2, 9.1) ✅
실제 기준 머신(8코어)에서 성능을 측정해 기본 스레드 정책을 확정한다.

- [x] 10분 내외 샘플 영상(`Kagami.no.Kojou...mkv` 2m4.7s 원본 및 5x 10m23.4s)으로 스레드 `2 / 4 / 6` 처리 시간 측정 (`26.53s / 19.04s / 16.54s`)
- [x] `4 → 6` 성능 향상폭 확인 (**13.1%** ≥ 10%) → **자동 기본값 6 유지** 확정
- [x] 1시간 영상 환산 처리 시간 확인 (스레드 6 기준 약 1분 36초, `RTF 0.027`) 및 [srtrain.md](file:///Users/seokju/Downloads/srtrain.md) 9.1절에 벤치마크 결과 기록
- [x] 생성된 일본어 SRT 품질/타이밍/줄바꿈 확인 완료 (초기 VAD·자막 규칙 유지)

**완료 기준**: 자동 스레드 기본값이 데이터 기반으로 확정되고 문서에 기록된다.

---

### Phase 3. Fyne GUI 구현 (스펙 12장-3, 8장) ✅
단순하고 안정적인 3영역 데스크톱 UI를 구현한다.

- [x] **기본 창 및 3영역 레이아웃** (`cmd/srtrain/`):
  - 상단: 드래그&드롭 영역 (`SetOnDropped`) + 클릭 시 파일 선택 다이얼로그
  - 중앙: 파일 큐 목록 및 상태 표시 (`대기` / `처리 중 XX%` / `완료 · <lang> <경로>` / `실패 · <사유>` / `취소됨` / `건너뜀`)
  - 하단: 스레드 선택 드롭다운 (`자동(N)` / `1` / `2` / `4` / `6`, "(다음 파일부터 적용)" 안내) + `[취소]` 버튼
  - 창 최소 크기 지정 (고정 크기 아님), 시스템 한글 폰트 테마([theme.go](file:///Users/seokju/Downloads/SRTrainProject/cmd/srtrain/theme.go)) 적용
- [x] **큐 및 비동기 스레드 안전성** ([queue.go](file:///Users/seokju/Downloads/SRTrainProject/cmd/srtrain/queue.go)):
  - 단일 워커 고루틴으로 순차 처리 (처리 중 추가 드롭 시 큐 뒤에 추가)
  - 모든 백그라운드 UI 갱신에 `fyne.Do` 적용
  - 취소 시 현재 파일 중단 + 임시 파일 정리 + 다음 파일 계속 진행
- [x] **덮어쓰기 확인 다이얼로그** (7장):
  - 기존 `.srt` 존재 시 `fyne.Do` + 채널 대기로 확인 팝업 표시 (큐 처리 중 "모두 덮어쓰기 / 모두 건너뛰기" 제공)
- [x] **1차 확장자 필터링**:
  - 지원 미디어 확장자 외 파일은 큐에 추가하지 않고 짧은 안내 표시 (최종 검증은 `ffprobe`)
- [x] **빌드 검증**: `make gui && make test` 성공 (`./srtrain` 생성)

**완료 기준**: 다중 파일 드롭, 처리 중 추가 드롭, 취소, 덮어쓰기 다이얼로그가 크래시나 데드락 없이 동작한다.

---

### Phase 4. 에러 처리, 패키징 및 최종 검증 (스펙 12장-4, 10장, 13장)
실사용 배포 폴더 형태를 완성하고 모든 예외 상황과 OS 호환성을 검증한다.

- [x] **시작 시 사전 점검 및 안내 화면** (3장, 10장):
  - 모델 파일 누락 시 필요한 파일 목록과 `models/` 경로 안내 화면 표시 (`cmd/srtrain/main.go`, `internal/model`)
  - `ffmpeg`/`ffprobe` 미발견 시 설치 또는 앱 폴더 복사 안내 표시 (`cmd/srtrain/main.go`)
- [x] **예외 케이스 점검** (10장):
  - 오디오 스트림 없음 / 손상된 파일 → 해당 파일만 실패 처리, 큐 계속 진행 검증 완료
  - 음성 미감지 → 빈 SRT 생성 안 함, `"음성이 감지되지 않음"` 표시 검증 완료
  - 입력 폴더 쓰기 실패 → `output/` 폴백 및 실제 저장 경로 표시 검증 완료
  - 처리 중 취소(`SIGINT`) → 임시 WAV 정리 및 SRT 미생성 검증 완료
- [x] **배포 폴더 구성 및 바이너리 검증** (3장):
  - `Makefile` `package` 타깃 추가 및 `dist/SRTrain/` 폴더 구성 완료 (`srtrain`, `config.json`, `lib/`, `models/`, `ffmpeg`, `ffprobe`)
  - `install_name_tool`로 Go 모듈 캐시 rpath 제거 완료 (`LC_RPATH`: `@executable_path/lib` 단일 유지)
  - `otool -L srtrain` 및 `otool -L lib/libsherpa-onnx-c-api.dylib`로 `@rpath` 참조 검증 완료
  - `/tmp` 등 다른 작업 디렉토리에서 실행 테스트 (`os.Executable()` 기준 `config.json`, `models/`, `ffmpeg` 인식 검증 완료)
- [ ] **최종 완료 기준 체크** (13장):
  - [x] 한/중/일/영 영상 자동 감지 및 싱크 확인
  - [x] 다중 파일 순차 처리 및 중간 실패/취소 격리 확인
  - [ ] GUI 수동 실동작 점검 (드래그&드롭, 한글 폰트, 덮어쓰기 다이얼로그, 창 리사이즈)
  - [ ] macOS Monterey(12) 실기 실행 확인 (`xattr -cr SRTrain/` 필요 시 적용; 실패 시 Go 1.26.x로 재빌드)

---

## 향후 확장 지점 (1차 범위 제외, 구조만 유지)
- `Segment.Translated` 및 `internal/translate/` (NLLB-200 ONNX int8 또는 소형 LLM GGUF, `Lang == "ko"` 건너뛰기)
- 기존 `.srt` 드롭 시 번역 전용 실행
- 오디오 스트림 선택 UI / 자막 규칙 수치 GUI 설정
