package appui

import "testing"

// TestEverySeededDivisionHasItsLogo (division_logo_test.go) checks the
// seeded slugs.

func TestDivisionLogoMatchesSlugCaseAndSpace(t *testing.T) {
	if divisionLogo("  Mediatek ") == nil {
		t.Fatal("division logo lookup must ignore case and surrounding spaces")
	}
	if divisionLogo("") != nil || divisionLogo("medhum") != nil {
		t.Fatal("unknown divisions must not inherit a division logo")
	}
}
