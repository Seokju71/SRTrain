# SRTrain 작업 핸드오프 (Handoff)

> 작성일: 2026-12-18  
> 워크스페이스: `/Users/seokju/Downloads/SRTrainProject`  
> 기준 스펙: [srtrain.md](file:///Users/seokju/Downloads/srtrain.md)  
> 로드맵: [ROADMAP.md](file:///Users/seokju/Downloads/SRTrainProject/ROADMAP.md)

---

## 1. 현재 진행 상태

- **Phase 0 (환경 준비 및 스캐폴딩)**: ✅ 완료
- **Phase 1 (코어 파이프라인 및 CLI 검증)**: ✅ 완료
- **Phase 2 (스레드 벤치마크 및 파라미터 튜닝)**: ✅ 완료
- **Phase 3 (Fyne GUI 구현 및 빌드 검증)**: ✅ 완료
- **Phase 4 (에러 케이스 검증, rpath 정리, 배포 폴더 패키징 및 최종 검증)**: ⏳ **다음 작업**

---

## 2. 빌드/실행 환경 및 확정 결정사항

| 항목 | 현재 구성 | 비고 |
|---|---|---|
| OS / CPU | macOS 13.7.8 (Ventura) `x86_64`, 물리 8코어 | 기준 머신 |
| Go | `go1.27.4` (`/usr/local/bin/go`), `GOTOOLCHAIN=local` | 사용자 결정: 현재 Go 버전 유지 + `MACOSX_DEPLOYMENT_TARGET=12.0`으로 빌드 (`minos 12.0` 설정됨). 단, `go.o`가 13.0 타깃이라는 링커 경고가 있으므로 Phase 4에서 Monterey 실기 확인 필요(실행 실패 시 Go 1.26.x로 재빌드) |
| GUI | `fyne.io/fyne/v2 v2.8.5` | macOS 시스템 한글 폰트(`/System/Library/Fonts/Supplemental/AppleGothic.ttf`) 테마 래퍼 적용 완료 |
| ASR / VAD | `github.com/k2-fsa/sherpa-onnx-go v1.13.8` | `libsherpa-onnx-c-api.dylib`, `libonnxruntime.dylib` (`@rpath`, `minos 10.15`), `sense-voice/model.int8.onnx` (228MB), `silero_vad.onnx` (629KB) |
| 미디어 도구 | 정적 `ffmpeg` / `ffprobe` 9.1 (`minos 12.0`) | 프로젝트 루트에 배치 완료 (`martin-riedl.de` Intel release 빌드) |
| 자동 스레드 기본값 | **6** (`min(6, 물리코어)`) | Phase 2 10분 벤치마크에서 `4 → 6` 이득 13.1% 확인으로 6 유지 확정 |

---

## 3. 프로젝트 구조 및 주요 파일

```text
SRTrainProject/
├── ROADMAP.md                 단계별 진행 현황
├── HANDOFF.md                 현재 핸드오프 문서
├── Makefile                   cli / gui / test / clean 타깃
├── go.mod, go.sum             Go 모듈 (sherpa-onnx-go v1.13.8, fyne v2.8.5)
├── .gitignore                 바이너리·모델·config.json 제외
├── srtrain                    빌드된 Fyne GUI 실행 파일
├── srtrain-cli                빌드된 CLI 실행 파일
├── ffmpeg, ffprobe            정적 macOS x86_64 바이너리 (9.1)
├── lib/
│   ├── libsherpa-onnx-c-api.dylib
│   └── libonnxruntime.dylib
├── models/
│   ├── silero_vad.onnx
│   └── sense-voice/
│       ├── model.int8.onnx
│       └── tokens.txt
├── cmd/
│   ├── srtrain/
│   │   ├── main.go            Fyne 앱 진입점, 시작 시 모델/ffmpeg 누락 안내 화면
│   │   ├── ui.go              3영역 레이아웃, 드롭존, 파일목록, 하단바, 덮어쓰기 다이얼로그(fyne.Do+채널)
│   │   ├── queue.go           단일 워커 순차 큐, 개별 취소, 배치 덮어쓰기 정책
│   │   └── theme.go           한글 폰트 테마 래퍼
│   └── srtrain-cli/
│       └── main.go            CLI 검증 및 벤치마크 도구
└── internal/
    ├── config/                os.Executable() 기준 경로, config.json, 물리 코어 감지
    ├── model/                 필수 모델 파일 존재 검증 및 안내 메시지
    ├── media/                 ffmpeg/ffprobe 탐색(LookPath→macOS 기본경로→앱폴더), Probe, WAV 추출
    ├── asr/                   Silero VAD + SenseVoice, 16kHz PCM WAV 스트리밍 로더, 태그/언어 파싱 + 테스트
    ├── subtitle/              7단계 세그먼트 정리 규칙, 대표 언어, UTF-8 SRT 출력/폴백 + 테스트
    └── pipeline/              전체 파이프라인 조율, 진행률/취소/덮어쓰기 콜백
```

---

## 4. 완료된 검증 요약

- **단위 테스트**: `make test` 통과 (`internal/asr`, `internal/subtitle`)
- **다국어 CLI 종단간 검증**: 한(`ko`) / 영(`en`) / 일(`ja`) / 중(`zh`) 4개 언어 모두 자동 감지·태그 제거·2줄 줄바꿈·SRT 출력 정상 확인
- **Phase 2 벤치마크** (`Kagami.no.Kojou...mkv`, 일본어 10m 23.4s / 148세그먼트):
  - 2스레드: `26.53s` (RTF `0.043`, 1시간 환산 약 2분 33초)
  - 4스레드: `19.04s` (RTF `0.031`, 1시간 환산 약 1분 50초, -28.2%)
  - 6스레드: `16.54s` (RTF `0.027`, 1시간 환산 약 1분 36초, **-13.1%**)

---

## 5. 다음 세션 작업 목록 (Phase 4)

### 5.1 예외 케이스 검증 및 보강
- [ ] **오디오 스트림 없는 영상 / 손상된 파일**: 실패 사유 표시 후 큐 계속 진행 확인 (테스트 코드 또는 CLI/GUI 검증)
- [ ] **무음 파일(말 구간 0개)**: 빈 SRT 미생성 및 `"음성이 감지되지 않음"` 상태 표시 확인
- [ ] **입력 폴더 쓰기 불가(읽기 전용)**: `output/` 폴백 저장 및 완료 메시지에 실제 경로 표시 확인
- [ ] **처리 중 취소**: 임시 WAV(`/tmp/srtrain-*.wav`) 정리 확인, SRT 미생성, 다음 큐 파일 계속 진행 확인
- [ ] **GUI 실동작 점검**: `./srtrain` 실행 후 드래그&드롭, 한글 폰트 렌더링, 덮어쓰기 다이얼로그(단일/다중 큐), 창 리사이즈 확인

### 5.2 rpath 정리 및 배포 폴더 패키징
- [ ] **Go 모듈 캐시 rpath 제거**: 현재 `sherpa-onnx-go-macos`의 `#cgo LDFLAGS` 때문에 바이너리에 `/Users/seokju/go/pkg/mod/...` rpath가 함께 들어감. `Makefile`에 `package` 타깃을 추가해:
  - `dist/SRTrain/` 구조 생성 (`srtrain`, `lib/`, `models/`, 선택적 `ffmpeg`/`ffprobe`)
  - `install_name_tool -delete_rpath <modcache_path> dist/SRTrain/srtrain` 실행해 `@executable_path/lib`만 남김
- [ ] **`otool -L` / `otool -l` 최종 확인**:
  - `dist/SRTrain/srtrain`이 `@rpath/libsherpa-onnx-c-api.dylib`, `@rpath/libonnxruntime.dylib`만 참조하고 `LC_RPATH`가 `@executable_path/lib`인지 확인
- [ ] **다른 작업 디렉토리 / Finder 실행 테스트**:
  - `cd /tmp && /path/to/dist/SRTrain/srtrain`으로 `os.Executable()` 기준 `config.json`, `models/`, `ffmpeg`, `output/` 정상 인식 확인

### 5.3 최종 완료 기준 점검 (스펙 13장)
- [ ] macOS Ventura(13) 및 Monterey(12)에서 동일 `SRTrain/` 폴더로 실행 확인 (`xattr -cr SRTrain/` 필요 시 적용)
- [ ] `ROADMAP.md` Phase 4 체크 완료 처리

---

## 6. 빠른 명령어

```bash
# 테스트 실행
make test

# CLI / GUI 빌드
make cli
make gui

# GUI 실행
./srtrain

# CLI 실행 예시
./srtrain-cli -threads 6 Kagami.no.Kojou.no.Mae.to.Ato.E01.1080p.WEB-DL.AAC2.0.H.264.ESub.mkv
```
