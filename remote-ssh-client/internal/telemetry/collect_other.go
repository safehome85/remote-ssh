//go:build !windows

package telemetry

import "runtime"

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

// Collect returns basic info on non-Windows platforms.
func Collect(agentVersion string) Snapshot {
	return Snapshot{
		OSVersion:    runtime.GOOS,
		AgentVersion: agentVersion,
	}
}
