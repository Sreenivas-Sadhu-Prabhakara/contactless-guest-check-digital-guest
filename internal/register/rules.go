package register

// The statutory figures this tool uses, each in ONE place, each annotated with
// its source and the date that source was checked. None of them is invented:
// the three time limits and the retention period are stated in the Immigration
// and Foreigners Rules, 2025, and were confirmed against the published Rules on
// 22 December 2026. The penalty wording is weaker — it comes from a law-firm
// note, not the bare statute — so it is shown as information to confirm, never
// as a computed figure.
//
// Every figure here is also an editable setting (see Settings): a tool that
// hard-codes a statutory number is a tool that is wrong the day the number
// changes. The seeds below are the starting values and the citations shown
// beside them in the interface.

// Seed time limits, in hours, and retention, in days. These are the defaults a
// fresh register starts with; the operator can change them under settings and
// the change is recorded as a settings entry in the register.
const (
	// SeedArrivalReportHours is the time within which a foreigner's arrival must
	// be reported on Form III.
	SeedArrivalReportHours = 24
	// SeedDepartureReportHours is the time within which the departure must be
	// reported.
	SeedDepartureReportHours = 24
	// SeedRetentionDays is the minimum time the guest record (with signature)
	// must be kept. One year.
	SeedRetentionDays = 365
)

// Source citations, shown in the interface beside every figure and verdict so a
// number is never a bare assertion.
const (
	SrcRules2025 = "Immigration and Foreigners Rules, 2025, rule 17 and Form III (in force from 1 September 2025; replaces the old Form C and the Registration of Foreigners Act). https://www.thc.nic.in/Central%20Governmental%20Rules/Immigration%20and%20Foreigners%20Rules,%202025..pdf"
	SrcOCI       = "Immigration and Foreigners Rules, 2025: Overseas Citizen of India (OCI) cardholders are reportable too. https://www.thc.nic.in/Central%20Governmental%20Rules/Immigration%20and%20Foreigners%20Rules,%202025..pdf"
	SrcRetention = "Immigration and Foreigners Rules, 2025: the guest record with signature must be kept electronically for at least one year. https://www.thc.nic.in/Central%20Governmental%20Rules/Immigration%20and%20Foreigners%20Rules,%202025..pdf"
	SrcPenalty   = "Penalty described in a law-firm note, not quoted here from the bare statute: up to Rs 3,00,000 fine, or up to 3 years imprisonment, or both. Confirm the current provision before relying on it. https://www.lkslaw.com/insights/articles/india-s-immigration-act-one-year-on-what-employers-need-to-know"
	SrcSarais    = "The state police guest-register format (historically under the Sarais Act, 1867) is NOT reproduced here. Whether that Act is still in force was not settled as of 22 December 2026, and the prescribed columns differ by state. The register layout this tool prints is its own working layout — check it against the format your local police require."
)

// PenaltyNote is the plain-text penalty line shown in the interface. It is
// information to confirm, not a number the tool calculates against.
const PenaltyNote = "Not reporting a foreigner's stay can carry a heavy penalty — a law-firm note describes up to Rs 3,00,000, or up to 3 years imprisonment, or both. This tool states no penalty figure of its own; confirm the current provision."
