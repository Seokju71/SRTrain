package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const MaxThreads = 6

// Paths holds all application paths resolved relative to the executable directory.
type Paths struct {
	BaseDir          string
	ConfigFile       string
	ModelsDir        string
	SenseVoiceDir    string
	SenseVoiceModel  string
	SenseVoiceTokens string
	SileroVADModel   string
	OutputDir        string
	BundledFFmpeg    string
	BundledFFprobe   string
}

// ResolvePaths computes all internal paths from os.Executable()'s directory.
// When running inside a macOS .app bundle (Contents/MacOS/<bin>), read-only
// assets (models, bundled ffmpeg/ffprobe) are resolved from Contents/Resources
// and writable files (config.json, output/) are stored under the user's config
// directory (~/Library/Application Support/SRTrain).
func ResolvePaths() (Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	exeDir := filepath.Dir(exe)
	if isMacOSAppBundle(exeDir) {
		resourcesDir := filepath.Join(filepath.Dir(exeDir), "Resources")
		userCfgDir, err := os.UserConfigDir()
		if err != nil {
			return Paths{}, err
		}
		dataDir := filepath.Join(userCfgDir, "SRTrain")
		return pathsFromDirs(resourcesDir, dataDir), nil
	}
	return PathsFromBaseDir(exeDir), nil
}

func isMacOSAppBundle(exeDir string) bool {
	if filepath.Base(exeDir) != "MacOS" {
		return false
	}
	contentsDir := filepath.Dir(exeDir)
	if filepath.Base(contentsDir) != "Contents" {
		return false
	}
	return filepath.Ext(filepath.Dir(contentsDir)) == ".app"
}

// PathsFromBaseDir computes all internal paths relative to the given base directory.
func PathsFromBaseDir(baseDir string) Paths {
	return pathsFromDirs(baseDir, baseDir)
}

func pathsFromDirs(resourcesDir, dataDir string) Paths {
	modelsDir := filepath.Join(resourcesDir, "models")
	senseVoiceDir := filepath.Join(modelsDir, "sense-voice")
	return Paths{
		BaseDir:          resourcesDir,
		ConfigFile:       filepath.Join(dataDir, "config.json"),
		ModelsDir:        modelsDir,
		SenseVoiceDir:    senseVoiceDir,
		SenseVoiceModel:  filepath.Join(senseVoiceDir, "model.int8.onnx"),
		SenseVoiceTokens: filepath.Join(senseVoiceDir, "tokens.txt"),
		SileroVADModel:   filepath.Join(modelsDir, "silero_vad.onnx"),
		OutputDir:        filepath.Join(dataDir, "output"),
		BundledFFmpeg:    filepath.Join(resourcesDir, "ffmpeg"),
		BundledFFprobe:   filepath.Join(resourcesDir, "ffprobe"),
	}
}

// Config represents persisted user settings in config.json.
type Config struct {
	Threads int `json:"threads"` // 0 = auto, >0 = fixed
}

// DefaultConfig returns the default application configuration.
func DefaultConfig() Config {
	return Config{Threads: 0}
}

// Load reads config.json. If it does not exist, it creates one with defaults.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := DefaultConfig()
			_ = Save(path, cfg) // best effort
			return cfg, nil
		}
		return DefaultConfig(), err
	}

	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig(), err
	}
	if cfg.Threads < 0 {
		cfg.Threads = 0
	}
	return cfg, nil
}

// Save writes config.json with indented JSON formatting, creating parent dirs if needed.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// AutoThreads returns the automatic thread count given physical core count.
// Spec 9: min(6, physicalCores), capped at 6 when physicalCores >= 8.
func AutoThreads(physicalCores int) int {
	if physicalCores <= 1 {
		return 1
	}
	if physicalCores >= MaxThreads {
		return MaxThreads
	}
	return physicalCores
}

// EffectiveThreads resolves the actual thread count to pass to ASR.
func EffectiveThreads(cfgThreads, physicalCores int) int {
	maxAllowed := AutoThreads(physicalCores)
	if cfgThreads <= 0 {
		return maxAllowed
	}
	if cfgThreads > maxAllowed {
		return maxAllowed
	}
	return cfgThreads
}

// ThreadChoices returns fixed thread options (subset of 1, 2, 4, 6) <= max allowed.
func ThreadChoices(physicalCores int) []int {
	maxAllowed := AutoThreads(physicalCores)
	candidates := []int{1, 2, 4, 6}
	out := make([]int, 0, len(candidates))
	for _, c := range candidates {
		if c <= maxAllowed {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		out = append(out, 1)
	}
	return out
}
