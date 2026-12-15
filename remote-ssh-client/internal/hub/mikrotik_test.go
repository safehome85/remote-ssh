package hub

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestParseRouterOSResource(t *testing.T) {
	sample := `
                   uptime: 2w3d4h5m6s
                  version: 7.16.1 (stable)
               build-time: 2024-10-10 14:03:32
         factory-software: 7.10
              free-memory: 192.0MiB
             total-memory: 256.0MiB
                      cpu: ARM64
                cpu-count: 4
                 cpu-load: 12%
           free-hdd-space: 85.5MiB
          total-hdd-space: 128.0MiB
               board-name: hAP ax3
`
	tel := parseRouterOSResource(sample)
	if tel.OSVersion != "RouterOS 7.16.1 (stable)" {
		t.Fatalf("unexpected OSVersion: %q", tel.OSVersion)
	}
	if tel.CPUPercent != 12 {
		t.Fatalf("unexpected CPUPercent: %v", tel.CPUPercent)
	}
	if tel.RAMPercent != 25 {
		t.Fatalf("unexpected RAMPercent: %v", tel.RAMPercent)
	}
	wantUp := uint64(2*7*86400 + 3*86400 + 4*3600 + 5*60 + 6)
	if tel.UptimeSec != wantUp {
		t.Fatalf("unexpected UptimeSec: got %d, want %d", tel.UptimeSec, wantUp)
	}
}

func TestMikroTikCheckinAndLookup(t *testing.T) {
	dir := t.TempDir()
	srv := NewServerWithConfig(Config{
		EnrollToken: "tok-mk",
		AdminUser:   "admin",
		AdminPass:   "secret",
		StatePath:   filepath.Join(dir, "clients.json"),
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/mikrotik/checkin?token=tok-mk&id=mk-123&name=Office-MK&vpn_ip=10.99.1.2&vpn_type=WireGuard&ver=7.16&board=RB5009&cpu=8&free_mem=512MiB&total_mem=1024MiB&uptime=1d2h")
	if err != nil {
		t.Fatalf("checkin request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	_, _, info, ok := srv.registry.LookupTarget("Office-MK")
	if !ok {
		t.Fatalf("expected Office-MK to be online and found")
	}
	if info.Platform != "mikrotik" || info.SSHHost != "10.99.1.2" {
		t.Fatalf("unexpected client info: %+v", info)
	}
}

func TestParseROSDetailBlocksAndExtra(t *testing.T) {
	raw := `Flags: X - disabled, R - running
 0  R ;;; WAN port
      name="ether1" type="ether" mtu=1500 mac-address=D4:CA:6D:11:22:33 rx-byte=12345 tx-byte=67890
 1 X  name="ether2" type="ether" mtu=1500 mac-address=D4:CA:6D:11:22:34
`
	items := parseROSDetailBlocks(raw)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0]["name"] != "ether1" || items[0]["_comment"] != "WAN port" || items[0]["rx-byte"] != "12345" {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1]["name"] != "ether2" || items[1]["_flags"] != "X" {
		t.Fatalf("unexpected second item: %+v", items[1])
	}

	var tel Telemetry
	parseMikroTikExtra("wan_ip=1.2.3.4\nwan_rx=2500000\nwan_tx=1000000\ndhcp_cnt=7\nwifi_cnt=3\ninet_ping=00:00:00.024\n", &tel)
	if tel.WANIP != "1.2.3.4" || tel.WANRxBps != 2500000 || tel.DHCPCount != 7 || tel.WifiCount != 3 || tel.InetPingMs != 12 {
		t.Fatalf("unexpected extra telemetry: %+v", tel)
	}
}
