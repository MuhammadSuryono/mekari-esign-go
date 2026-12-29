package service

import "testing"

func TestValidateServiceName(t *testing.T) {
	valid := []string{"MekariEsign", "MekariEsign_Cabang2", "esign.dev-01"}
	for _, name := range valid {
		if err := ValidateServiceName(name); err != nil {
			t.Errorf("expected %q to be valid: %v", name, err)
		}
	}

	invalid := []string{"", "Mekari Sign", `Mekari"Esign`, "../evil", "Mekari:Esign"}
	for _, name := range invalid {
		if err := ValidateServiceName(name); err == nil {
			t.Errorf("expected %q to be invalid", name)
		}
	}
}

func TestDisplayNameAndTaskName(t *testing.T) {
	if got := DisplayNameFor(DefaultServiceName); got != DefaultServiceDisplayName {
		t.Fatalf("unexpected default display name: %q", got)
	}
	if got := DisplayNameFor("MekariEsignCabang2"); got != "Mekari E-Sign Service (MekariEsignCabang2)" {
		t.Fatalf("unexpected custom display name: %q", got)
	}
	if got := UpdaterTaskNameFor(DefaultServiceName); got != "MekariEsignUpdater" {
		t.Fatalf("unexpected default task name: %q", got)
	}
	if got := UpdaterTaskNameFor("MekariEsignCabang2"); got != "MekariEsignUpdater_MekariEsignCabang2" {
		t.Fatalf("unexpected custom task name: %q", got)
	}
}
