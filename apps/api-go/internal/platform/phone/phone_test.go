package phone

import "testing"

func TestParse(t *testing.T) {
	for value, want := range map[string]string{
		"0241234567": "233241234567", "+233 24 123 4567": "233241234567", "233-24-123-4567": "233241234567",
		"+447700900123": "", "024123456": "", "02412345678": "", "": "", "phone": "",
	} {
		if number, ok := Parse(value); ok != (want != "") || ok && number != want {
			t.Errorf("%q: %q, %t", value, number, ok)
		}
	}
	if mask := Mask("233241234567"); mask != "+233 •• ••• 4567" {
		t.Error(mask)
	}
}
