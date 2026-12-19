package config

import (
	"bufio"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// PhysicalCores detects the number of physical CPU cores.
// macOS: sysctl -n hw.physicalcpu
// Linux: unique (physical id, core id) pairs in /proc/cpuinfo
func PhysicalCores() int {
	switch runtime.GOOS {
	case "darwin":
		if n := darwinPhysicalCores(); n > 0 {
			return n
		}
	case "linux":
		if n := linuxPhysicalCores(); n > 0 {
			return n
		}
	}
	if n := runtime.NumCPU(); n > 0 {
		return n
	}
	return 1
}

func darwinPhysicalCores() int {
	out, err := exec.Command("sysctl", "-n", "hw.physicalcpu").Output()
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func linuxPhysicalCores() int {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return 0
	}
	defer f.Close()

	type coreKey struct {
		physID string
		coreID string
	}
	seen := make(map[coreKey]struct{})
	var curPhys, curCore string

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			if curPhys != "" || curCore != "" {
				seen[coreKey{physID: curPhys, coreID: curCore}] = struct{}{}
				curPhys, curCore = "", ""
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "physical id":
			curPhys = v
		case "core id":
			curCore = v
		}
	}
	if curPhys != "" || curCore != "" {
		seen[coreKey{physID: curPhys, coreID: curCore}] = struct{}{}
	}
	return len(seen)
}
