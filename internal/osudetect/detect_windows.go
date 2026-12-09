//go:build windows

package osudetect

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW          = kernel32.NewProc("Process32FirstW")
	procProcess32NextW           = kernel32.NewProc("Process32NextW")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x1000
	maxPath                        = 260
)

type processEntry32W struct {
	Size              uint32
	CntUsage          uint32
	ProcessID         uint32
	DefaultHeapID     uintptr
	ModuleID          uint32
	CntThreads        uint32
	ParentProcessID   uint32
	PriClassBase      int32
	Flags             uint32
	ExeFile           [maxPath]uint16
}

func Detect(configuredSongsDir string) Status {
	exePath, found := findRunningOsuExe()
	status := Status{
		Running: found,
		Version: VersionNone,
		ExePath: exePath,
	}
	if found {
		status.Version = ClassifyExecutable(exePath)
	}

	status.StableSongsDir = resolveStableSongsDir(configuredSongsDir, status)
	return status
}

func findRunningOsuExe() (string, bool) {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == uintptr(syscall.InvalidHandle) {
		return "", false
	}
	defer syscall.CloseHandle(syscall.Handle(snap))

	var entry processEntry32W
	entry.Size = uint32(unsafe.Sizeof(entry))

	ret, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	for ret != 0 {
		name := syscall.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, "osu!.exe") {
			if p := queryProcessPath(entry.ProcessID); p != "" {
				return p, true
			}
			return name, true
		}
		ret, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&entry)))
	}
	return "", false
}

func queryProcessPath(pid uint32) string {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	ret, _, _ := procQueryFullProcessImageNameW.Call(
		uintptr(h),
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:size])
}

func resolveStableSongsDir(configured string, status Status) string {
	if trimmed := strings.TrimSpace(configured); trimmed != "" {
		if abs, err := filepath.Abs(trimmed); err == nil {
			return abs
		}
		return trimmed
	}

	if status.Running && status.Version == VersionStable && status.ExePath != "" {
		candidate := filepath.Join(filepath.Dir(status.ExePath), "Songs")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}

	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		candidate := filepath.Join(localAppData, "osu!", "Songs")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}

	if regExe := findStableExeFromRegistry(); regExe != "" {
		candidate := filepath.Join(filepath.Dir(regExe), "Songs")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}

	return ""
}

func findStableExeFromRegistry() string {
	for _, key := range []string{
		`HKCU\Software\Classes\osu\shell\open\command`,
		`HKCR\osu\shell\open\command`,
	} {
		out, err := exec.Command("reg", "query", key, "/ve").Output()
		if err != nil {
			continue
		}
		text := string(out)
		idx := strings.Index(strings.ToLower(text), "osu!.exe")
		if idx == -1 {
			continue
		}
		end := idx + len("osu!.exe")
		prefix := text[:end]
		if q := strings.LastIndexByte(prefix, '"'); q != -1 {
			candidate := prefix[q+1:]
			if ClassifyExecutable(candidate) == VersionStable {
				return candidate
			}
		}
	}
	return ""
}
