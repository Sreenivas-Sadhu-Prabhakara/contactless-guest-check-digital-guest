package register

import (
	"fmt"
	"strings"
)

// CheckStay validates a stay's own fields — the things that are wrong about it
// whatever else is on the register. Relationships to other entries (a departure
// pointing at a missing stay, say) are checked in replay.
func CheckStay(s Stay) []string {
	var bad []string
	if strings.TrimSpace(s.Name) == "" {
		bad = append(bad, "a guest needs a name")
	}
	if strings.TrimSpace(s.Address) == "" {
		bad = append(bad, "a guest needs an address")
	}
	if strings.TrimSpace(s.IDType) == "" || strings.TrimSpace(s.IDNumber) == "" {
		bad = append(bad, "record the identity document type and its number")
	}
	if strings.TrimSpace(s.Purpose) == "" {
		bad = append(bad, "record the purpose of the visit")
	}
	if _, ok := ParseInstant(s.ArrivedAt); !ok {
		bad = append(bad, "record the date and time of arrival (the Form III clock runs from it)")
	}
	if s.Accompanying < 0 {
		bad = append(bad, "the number of people accompanying cannot be negative")
	}
	if s.ArrivalWindow <= 0 || s.DepartWindow <= 0 {
		bad = append(bad, "the reporting windows must be a whole number of hours greater than nought")
	}
	if s.StayFrom != "" && s.StayTo != "" && s.StayTo < s.StayFrom {
		bad = append(bad, fmt.Sprintf("the expected departure %s is before the arrival day %s", s.StayTo, s.StayFrom))
	}
	if yesNo(s.IndianCitizen) == "unknown" && strings.TrimSpace(s.IndianCitizen) != "" && strings.ToLower(strings.TrimSpace(s.IndianCitizen)) != "unknown" {
		bad = append(bad, fmt.Sprintf("citizenship %q is not yes, no or unknown", s.IndianCitizen))
	}
	return bad
}

// CheckSettings validates a settings entry.
func CheckSettings(s Settings) string {
	switch {
	case s.ArrivalWindow <= 0 || s.DepartWindow <= 0:
		return "the Form III reporting windows must be a whole number of hours greater than nought"
	case s.RetentionDays <= 0:
		return "the record-keeping period must be a whole number of days greater than nought"
	}
	return ""
}
