package register

import (
	"encoding/csv"
	"io"
	"strconv"
)

// WriteCSV writes the given stays as a guest register in CSV, one row per stay,
// for the range an inspector asked for. It is the tool's OWN working layout —
// not a reproduction of any state's prescribed register form — and the header
// row and the docs say so. Every field is quoted by encoding/csv, so a comma or
// newline in an address cannot shift the columns.
func WriteCSV(w io.Writer, stays []*StayState) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"Guest no", "Name", "Address", "Nationality", "Indian citizen", "OCI cardholder",
		"ID type", "ID number", "Purpose", "Vehicle", "Accompanying", "Room",
		"Arrived at", "Expected departure", "Departed at", "Status",
		"Reportable", "Arrival Form III", "Departure Form III", "Corrected",
	})
	for _, s := range stays {
		_ = cw.Write([]string{
			strconv.Itoa(s.ID),
			s.Stay.Name,
			s.Stay.Address,
			s.Stay.Nationality,
			s.Stay.IndianCitizen,
			s.Stay.OCICardholder,
			s.Stay.IDType,
			s.Stay.IDNumber,
			s.Stay.Purpose,
			s.Stay.Vehicle,
			strconv.Itoa(s.Stay.Accompanying),
			s.Stay.Room,
			s.Stay.ArrivedAt,
			s.Stay.StayTo,
			s.DepartedAt,
			s.Status,
			s.Report.Code,
			filingCell(s.Arrival, s.Report.Code),
			filingCell(s.Departure, s.Report.Code),
			yesIf(s.Corrected),
		})
	}
	cw.Flush()
	return cw.Error()
}

func filingCell(f Filing, reportCode string) string {
	if !f.Required {
		// A guest whose citizenship is not stated is NOT a guest for whom Form III
		// is "not required" — their reportability is undetermined. Printing the
		// reassuring "not required" in the inspector-facing register would be the
		// false-negative class this tool exists to prevent, so say it plainly.
		if reportCode == RUnknown {
			return "undetermined — citizenship not stated"
		}
		return "not required"
	}
	if f.Filed {
		return "filed: " + f.Reference
	}
	return "NOT FILED"
}

func yesIf(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
