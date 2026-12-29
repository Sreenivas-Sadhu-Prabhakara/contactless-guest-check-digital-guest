package register

// Reportability: must a Form III be filed for this guest? The single most
// dangerous answer this tool can give is a falsely reassuring "no", so the
// logic is deliberately cautious — anything short of a clear "this guest is an
// Indian citizen and not an OCI cardholder" is reported as something to decide,
// never waved through.

// Reportability codes.
const (
	RReportable    = "reportable" // a Form III is required
	RNotReportable = "not"        // no Form III (Indian citizen, not OCI)
	RUnknown       = "unknown"    // citizenship not stated: decide before relying on it
)

// Report is the verdict for one guest, carrying the rule it rests on so it is
// never a bare yes/no.
type Report struct {
	Code    string `json:"code"`
	Summary string `json:"summary"`
	Rule    string `json:"rule"`
}

// Reportable decides from the two citizenship answers only. It never infers
// from the free-text nationality, because a typo there ("Inida") must not
// decide a filing — the operator answers the plain question instead.
func Reportable(indianCitizen, ociCardholder string) Report {
	oci := yesNo(ociCardholder)
	cit := yesNo(indianCitizen)

	// An OCI cardholder is reportable even if also described as Indian: the
	// Rules, 2025 bring OCI cardholders in, and this was the exact gap that the
	// old Form C regime left open.
	if oci == "yes" {
		return Report{RReportable, "Reportable: an OCI cardholder's stay must be reported on Form III.", SrcOCI}
	}
	switch cit {
	case "no":
		return Report{RReportable, "Reportable: a foreign national's stay must be reported on Form III within the arrival window, and again on departure.", SrcRules2025}
	case "yes":
		return Report{RNotReportable, "No Form III: recorded as an Indian citizen and not an OCI cardholder. Kept in the register all the same.", SrcRules2025}
	default:
		return Report{RUnknown, "Citizenship not stated — decide this before the guest is treated as not reportable. A blank answer is NOT a foreigner cleared; it is a question still open.", SrcRules2025}
	}
}
