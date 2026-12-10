package main

import "testing"

func TestIsDistrustedEmSignRoot(t *testing.T) {
	for _, name := range []string{
		"emSign ECC Root CA - G3",
		"CN=emSign ECC Root CA - G3; OU=emSign PKI",
	} {
		if !isDistrustedEmSignRoot(name) {
			t.Errorf("%q was not blocked", name)
		}
	}
	for _, name := range []string{
		"emSign Root CA - G1",
		"emSign ECC Root CA - C3",
		"Example Root CA",
	} {
		if isDistrustedEmSignRoot(name) {
			t.Errorf("%q was unexpectedly blocked", name)
		}
	}
}

func TestIsDistrustedEmSignIntermediateSPKI(t *testing.T) {
	if len(distrustedEmSignIntermediateSPKIs) != 8 {
		t.Fatalf("blocked %d emSign SPKIs, want 8", len(distrustedEmSignIntermediateSPKIs))
	}
	for fingerprint := range distrustedEmSignIntermediateSPKIs {
		if len(fingerprint) != 64 {
			t.Errorf("invalid SPKI fingerprint %q", fingerprint)
		}
	}
	if _, blocked := distrustedEmSignIntermediateSPKIs["00"]; blocked {
		t.Fatal("unexpectedly blocked unrelated SPKI")
	}
}
