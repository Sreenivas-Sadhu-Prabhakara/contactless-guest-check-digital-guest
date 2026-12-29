package register

import "testing"

// The reportability verdict must never read a blank or unclear answer as "no
// Form III". These cases pin that down.

func TestReportable(t *testing.T) {
	cases := []struct {
		name         string
		citizen, oci string
		want         string
	}{
		{"foreign national", "no", "no", RReportable},
		{"oci cardholder", "yes", "yes", RReportable}, // OCI wins even when 'Indian'
		{"oci cardholder, citizen blank", "", "yes", RReportable},
		{"plain indian citizen", "yes", "no", RNotReportable},
		{"citizenship blank", "", "no", RUnknown},
		{"citizenship blank, oci blank", "", "", RUnknown},
		{"citizenship garbage", "maybe", "no", RUnknown},
	}
	for _, c := range cases {
		got := Reportable(c.citizen, c.oci)
		if got.Code != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got.Code, c.want)
		}
		if got.Rule == "" {
			t.Errorf("%s: verdict carries no rule citation", c.name)
		}
	}
}

func TestBlankCitizenshipIsNotWavedThrough(t *testing.T) {
	// The whole point: a blank answer must NOT come back as not-reportable.
	if Reportable("", "no").Code == RNotReportable {
		t.Fatal("a blank citizenship was treated as not reportable — the dangerous false negative")
	}
}
