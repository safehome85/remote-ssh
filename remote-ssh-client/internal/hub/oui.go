package hub

import (
	"slices"
	"strings"
)

var ouiVendors = map[string]string{
	"74249F": "TP-Link / Router",
	"D80D17": "TP-Link",
	"CC32E5": "TP-Link",
	"50C7BF": "TP-Link",
	"B0BE76": "TP-Link",
	"C025E9": "TP-Link",
	"E894F6": "TP-Link",
	"2C3B70": "MikroTik",
	"488F5A": "MikroTik",
	"CC2DE0": "MikroTik",
	"D4CA6D": "MikroTik",
	"E48D8C": "MikroTik",
	"50FF20": "Keenetic",
	"10FEED": "D-Link",
	"B8A386": "D-Link",
	"10FFE0": "ASUS",
	"74563C": "Gigabyte",
	"7085C2": "ASRock",
	"A8A159": "ASRock",
	"9C6B00": "ASRock",
	"3C52A1": "HP",
	"3C6AD2": "HP",
	"9C934E": "Xerox",
	"0000AA": "Xerox",
	"EC3A56": "Canon / Printer",
	"001E8F": "Canon",
	"0026AB": "Epson",
	"001BA9": "Brother",
	"00C0EE": "Kyocera",
	"4CEBBD": "Intel / PC",
	"8C902D": "Intel / PC",
	"581CF8": "Intel / PC",
	"3460F9": "TP-Link",
	"CCBABD": "Xiaomi",
	"98FE3E": "Realtek / PC",
	"00E04C": "Realtek",
	"04D4C4": "ASUSTek",
	"F02F74": "ASUSTek",
	"001B63": "Apple",
	"A483E7": "Apple",
	"BC5436": "Hikvision",
	"4419B6": "Hikvision",
	"C056E3": "Hikvision",
	"3CEFFB": "Dahua",
	"9002A9": "Dahua",
}

func lookupMACVendor(mac string) string {
	clean := strings.ToUpper(strings.NewReplacer("-", "", ":", "", ".", "").Replace(mac))
	if len(clean) < 6 {
		return ""
	}
	return ouiVendors[clean[:6]]
}

func guessDeviceType(ip, hostname, vendor, title string, ports []int) string {
	low := strings.ToLower(hostname + " " + vendor + " " + title)
	if strings.HasSuffix(ip, ".1") || slices.Contains(ports, 8291) ||
		strings.Contains(low, "mikrotik") || strings.Contains(low, "tp-link") ||
		strings.Contains(low, "keenetic") || strings.Contains(low, "router") || strings.Contains(low, "d-link") {
		return "🌐 Роутер"
	}
	if slices.Contains(ports, 9100) || strings.Contains(low, "xerox") ||
		strings.Contains(low, "printer") || strings.Contains(low, "kyocera") ||
		strings.Contains(low, "epson") || strings.Contains(low, "brother") || strings.Contains(low, "xrx") {
		return "🖨 Принтер"
	}
	if slices.Contains(ports, 554) || strings.Contains(low, "hikvision") || strings.Contains(low, "dahua") {
		return "📷 Камера"
	}
	if strings.Contains(low, "macbook") || strings.Contains(low, "apple") || strings.Contains(low, "iphone") {
		return "🍎 Apple"
	}
	if slices.Contains(ports, 7070) || slices.Contains(ports, 3389) || slices.Contains(ports, 445) || slices.Contains(ports, 22) {
		return "💻 ПК / Сервер"
	}
	return "🔌 Устройство"
}
