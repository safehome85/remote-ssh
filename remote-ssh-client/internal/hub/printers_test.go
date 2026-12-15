package hub

import (
	"reflect"
	"testing"
)

func TestMatchPrinterDriver(t *testing.T) {
	drivers := []string{
		"Microsoft Print to PDF",
		"Microsoft XPS Document Writer",
		"Microsoft IPP Class Driver",
		"Kyocera ECOSYS M2040dn KX",
		"HP LaserJet Pro M428f-M429f PCL-6 (V4)",
	}

	if got := matchPrinterDriver("Kyocera ECOSYS M2040dn", drivers, true); got != "Kyocera ECOSYS M2040dn KX" {
		t.Fatalf("expected Kyocera match, got %q", got)
	}
	if got := matchPrinterDriver("HP LaserJet Pro MFP M428fdw", drivers, true); got != "HP LaserJet Pro M428f-M429f PCL-6 (V4)" {
		t.Fatalf("expected HP M428 match, got %q", got)
	}
	if got := matchPrinterDriver("Canon i-SENSYS MF443dw", drivers, true); got != "Microsoft IPP Class Driver" {
		t.Fatalf("expected IPP fallback when ippOpen=true, got %q", got)
	}
	if got := matchPrinterDriver("Canon i-SENSYS MF443dw", drivers, false); got != "" {
		t.Fatalf("expected empty when no match and ippOpen=false, got %q", got)
	}
	if got := matchPrinterDriver("", drivers, true); got != "Microsoft IPP Class Driver" {
		t.Fatalf("expected IPP fallback for empty model when ippOpen=true, got %q", got)
	}
}

func TestParseINFDrivers(t *testing.T) {
	inf := `; Sample Windows Printer INF
[Version]
Signature="$Windows NT$"
Class=Printer

[Manufacturer]
%HP%=HP_Models,NTamd64,NTamd64.10.0

[HP_Models.NTamd64]
"HP Universal Printing PCL 6" = HP_UPD_PCL6,USBPRINT\HP...
%HP_M428% = HP_M428_INST,WSDPRINT\HP...
"HP Universal Printing PCL 6" = HP_UPD_PCL6_2,LPTENUM\HP...

[HP_Models.NTamd64.10.0]
"HP LaserJet Pro M404-M405 PCL-6" = HP_M404,USBPRINT\HP...

[Strings]
HP = "HP"
HP_M428 = "HP LaserJet Pro M428f-M429f PCL-6"
`
	got := parseINFDrivers(inf)
	want := []string{
		"HP Universal Printing PCL 6",
		"HP LaserJet Pro M428f-M429f PCL-6",
		"HP LaserJet Pro M404-M405 PCL-6",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseINFDrivers() = %v, want %v", got, want)
	}
}
