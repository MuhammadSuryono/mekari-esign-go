package updater

import (
	"strings"
	"testing"
)

func TestBuildUpdateScriptUsesServiceName(t *testing.T) {
	script := buildUpdateScript("MekariEsignCabang2", `C:\Apps\Cabang2\mekari-esign.exe`, `C:\Apps\Cabang2\.backup\old.exe.bak`, `C:\Temp\new\mekari-esign.exe`)

	for _, want := range []string{
		"net stop MekariEsignCabang2 2>nul",
		"net start MekariEsignCabang2",
		`copy /y "C:\Temp\new\mekari-esign.exe" "C:\Apps\Cabang2\mekari-esign.exe"`,
		`del "%~f0"`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("expected script to contain %q, got:\n%s", want, script)
		}
	}

	if strings.Contains(script, "net stop MekariEsign ") {
		t.Errorf("script should not stop the default service: %s", script)
	}
}

func TestApplyUpdateForServiceRejectsInvalidName(t *testing.T) {
	u := NewDefaultUpdater()
	if err := u.ApplyUpdateForService("dummy.zip", "MekariEsign & calc"); err == nil {
		t.Fatal("expected error for unsafe service name")
	}
}
