//go:build windows

package telemetry

import (
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetTickCount64       = kernel32.NewProc("GetTickCount64")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// Snapshot holds host metrics for the agent.
type Snapshot struct {
	OSVersion    string  `json:"os_version"`
	AgentVersion string  `json:"agent_version"`
	UptimeSec    uint64  `json:"uptime_sec"`
	DiskFreeGB   float64 `json:"disk_free_gb"`
	CPUPercent   float64 `json:"cpu_percent"`
	RAMPercent   float64 `json:"ram_percent"`
	SpeedMbps    float64 `json:"speed_mbps,omitempty"`
}

// Collect gathers Windows OS version, uptime, free disk, CPU %, and RAM %.
func Collect(agentVersion string) Snapshot {
	return Snapshot{
		OSVersion:    winVersion(),
		AgentVersion: agentVersion,
		UptimeSec:    uptimeSeconds(),
		DiskFreeGB:   diskFreeGB(`C:\`),
		CPUPercent:   cpuPercent(),
		RAMPercent:   ramPercent(),
	}
}

func winVersion() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "Windows"
	}
	defer k.Close()
	prod, _, _ := k.GetStringValue("ProductName")
	build, _, _ := k.GetStringValue("CurrentBuildNumber")
	if prod == "" {
		prod = "Windows"
	}
	if build != "" {
		return fmt.Sprintf("%s (%s)", prod, build)
	}
	return prod
}

func uptimeSeconds() uint64 {
	ret, _, _ := procGetTickCount64.Call()
	return uint64(ret) / 1000
}

func diskFreeGB(root string) float64 {
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return 0
	}
	var freeBytesAvailable, totalBytes, totalFreeBytes uint64
	err = windows.GetDiskFreeSpaceEx(ptr, (*uint64)(unsafe.Pointer(&freeBytesAvailable)), (*uint64)(unsafe.Pointer(&totalBytes)), (*uint64)(unsafe.Pointer(&totalFreeBytes)))
	if err != nil {
		return 0
	}
	return float64(freeBytesAvailable) / (1024 * 1024 * 1024)
}

func ramPercent() float64 {
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	ret, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if ret == 0 {
		return 0
	}
	return float64(ms.MemoryLoad)
}

func cpuPercent() float64 {
	idle1, kernel1, user1, ok1 := systemTimes()
	if !ok1 {
		return 0
	}
	time.Sleep(300 * time.Millisecond)
	idle2, kernel2, user2, ok2 := systemTimes()
	if !ok2 {
		return 0
	}
	idle := float64(idle2 - idle1)
	total := float64((kernel2 - kernel1) + (user2 - user1))
	if total <= 0 {
		return 0
	}
	pct := (1.0 - idle/total) * 100.0
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return float64(int(pct*10)) / 10
}

func systemTimes() (idle, kernel, user uint64, ok bool) {
	var ftIdle, ftKernel, ftUser windows.Filetime
	ret, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&ftIdle)),
		uintptr(unsafe.Pointer(&ftKernel)),
		uintptr(unsafe.Pointer(&ftUser)),
	)
	if ret == 0 {
		return 0, 0, 0, false
	}
	toU64 := func(ft windows.Filetime) uint64 {
		return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
	}
	return toU64(ftIdle), toU64(ftKernel), toU64(ftUser), true
}
