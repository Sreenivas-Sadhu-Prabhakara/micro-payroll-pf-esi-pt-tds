package payroll

import (
	"strings"
	"testing"
	"time"
)

func TestECRLineShape(t *testing.T) {
	e := member("ECR", Rupees(20000), 0, Rupees(5000), 0)
	e.UAN = "100000000005"
	e.PAN = "ABCDE1234F"
	r, cfg := testRegister(t, e)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), []MonthlyInput{{Code: "ECR", LOPDays: 2}})
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}

	var buf strings.Builder
	if err := WriteECR(&buf, run); err != nil {
		t.Fatalf("writing the return file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("%d lines in the return file, want 1: %q", len(lines), buf.String())
	}
	fields := strings.Split(lines[0], ECRSeparator)
	if len(fields) != len(ECRHeader()) {
		t.Fatalf("%d fields, want %d", len(fields), len(ECRHeader()))
	}

	line := lineFor(t, run, "ECR")
	want := []string{
		"100000000005",
		"ECR Name",
		"23333", // gross of 25,000 pro-rated over 28 of 30 days
		"18667", // fund wages of 20,000 pro-rated, above the ceiling
		"15000",
		"15000",
		"1800",
		"1250",
		"550",
		"2",
		"0",
	}
	// The wage columns come from the computation, not from this test's
	// arithmetic, so take the first four from the payslip.
	want[2] = itoa(line.EPF.GrossWages.WholeRupees())
	want[3] = itoa(line.EPF.PFWages.WholeRupees())
	for i := range want {
		if fields[i] != want[i] {
			t.Errorf("field %d (%s) = %q, want %q", i+1, ECRHeader()[i], fields[i], want[i])
		}
	}
	if line.EPF.PFWages != Rupees(15000) {
		t.Errorf("the fund wage in the return = %s, want the ceiling", line.EPF.PFWages)
	}
	if rows := ECRPreview(run); len(rows) != 1 || len(rows[0]) != len(ECRHeader()) {
		t.Errorf("the preview does not match the file: %+v", rows)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	negative := n < 0
	if negative {
		n = -n
	}
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func TestECRLeavesOutNonMembersAndCleansNames(t *testing.T) {
	odd := member("ODD", Rupees(10000), 0, 0, 0)
	odd.Name = "Rama#~#Krishna\tS"
	odd.UAN = "100000000006"
	outside := member("NOPF", Rupees(10000), 0, 0, 0)
	outside.EPFMember, outside.EPSMember = false, false
	r, cfg := testRegister(t, odd, outside)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	var buf strings.Builder
	if err := WriteECR(&buf, run); err != nil {
		t.Fatalf("writing the return: %v", err)
	}
	body := strings.TrimSpace(buf.String())
	if strings.Count(body, "\n") != 0 {
		t.Errorf("a non-member was written into the return file: %q", body)
	}
	fields := strings.Split(body, ECRSeparator)
	if fields[1] != "Rama Krishna S" {
		t.Errorf("the name in the return = %q; separators and tabs should be cleaned out", fields[1])
	}
}

func TestPayrollCSVHasARowPerEmployee(t *testing.T) {
	r, cfg := testRegister(t,
		member("AAA", Rupees(20000), 0, 0, 0),
		member("BBB", Rupees(30000), 0, 0, 0),
	)
	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	var buf strings.Builder
	if err := WritePayrollCSV(&buf, run); err != nil {
		t.Fatalf("writing the payroll sheet: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("%d lines, want a header and two rows", len(lines))
	}
	if !strings.HasPrefix(lines[0], "month,code,name") {
		t.Errorf("the header is %q", lines[0])
	}
	if !strings.Contains(lines[1], ",AAA,") || !strings.Contains(lines[2], ",BBB,") {
		t.Errorf("the rows are not in code order: %q / %q", lines[1], lines[2])
	}
	// Amounts in a CSV are ungrouped, so a spreadsheet reads them as numbers.
	if strings.Contains(lines[1], "\"") {
		t.Errorf("an amount was quoted, which means it was grouped: %q", lines[1])
	}
}

func TestEmployeeCSVRoundTrip(t *testing.T) {
	original := member("CSV", Rupees(18000), Rupees(2000), Rupees(6000), Rupees(4000))
	original.PAN = "ABCDE1234F"
	original.UAN = "100000000007"
	original.ESICNumber = "1234567890"
	original.JoinedOn = NewDate(2024, time.July, 1)
	original.VoluntaryPFRateBP = 525
	original.ContributeOnFullWage = true
	original.Declarations = Declarations{
		Regime:            "old",
		Section80C:        Rupees(150000),
		Section80D:        Rupees(25000),
		HousePropertyLoss: Rupees(180000),
		OtherIncome:       Rupees(40000),
	}
	original.Note = "a note with, a comma"
	r, _ := testRegister(t, original)

	var buf strings.Builder
	if err := WriteEmployeesCSV(&buf, r); err != nil {
		t.Fatalf("exporting: %v", err)
	}
	back, warnings, err := ReadEmployeesCSV(strings.NewReader(buf.String()))
	if err != nil {
		t.Fatalf("importing: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings on a clean round trip: %v", warnings)
	}
	if len(back) != 1 {
		t.Fatalf("%d employees came back", len(back))
	}
	got := back[0]
	got.Normalise()
	if got.Code != original.Code || got.Pay != original.Pay || got.Declarations != original.Declarations {
		t.Errorf("the record changed in the round trip:\n got %+v\nwant %+v", got, original)
	}
	if got.VoluntaryPFRateBP != 525 {
		t.Errorf("the voluntary rate came back as %s per cent", got.VoluntaryPFRateBP.Percent())
	}
	if got.JoinedOn != original.JoinedOn || !got.ContributeOnFullWage || got.Note != original.Note {
		t.Errorf("dates, flags or the note were lost: %+v", got)
	}
}

func TestEmployeeCSVWarnsAboutABadRowAndKeepsTheRest(t *testing.T) {
	sheet := strings.Join([]string{
		"code,name,basic,joined_on",
		"GOOD,Good Person,20000,2026-04-01",
		"BAD,Bad Date,20000,2026-02-30",
		"ALSOGOOD,Another,15000,",
		",No Code,10000,",
	}, "\n")
	employees, warnings, err := ReadEmployeesCSV(strings.NewReader(sheet))
	if err != nil {
		t.Fatalf("the whole file was refused for one bad row: %v", err)
	}
	if len(employees) != 3 {
		t.Errorf("%d rows were read, want 3 — the bad date should be the only one dropped", len(employees))
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "line 3") {
		t.Errorf("warnings = %v, want one naming line 3", warnings)
	}
}

func TestEmployeeCSVNeedsAHeader(t *testing.T) {
	if _, _, err := ReadEmployeesCSV(strings.NewReader("ABC,Someone,20000\n")); err == nil {
		t.Error("a file with no header row was accepted")
	}
	if _, _, err := ReadEmployeesCSV(strings.NewReader("")); err == nil {
		t.Error("an empty file was accepted")
	}
}

func TestChallanAddsUpToWhatIsRemitted(t *testing.T) {
	low := member("C1", Rupees(10000), 0, 0, 0)
	low.UAN, low.ESICNumber = "100000000008", "1234567890"
	high := member("C2", Rupees(80000), 0, Rupees(40000), Rupees(30000))
	high.PAN, high.UAN = "ABCDE1234F", "100000000009"
	r, cfg := testRegister(t, low, high)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	challan := BuildChallan(cfg, run)

	var sum Paise
	for _, line := range challan.EPF {
		sum += line.Amount
	}
	if sum != challan.EPFTotal || challan.EPFTotal != run.Totals.EPFChallanTotal() {
		t.Errorf("the fund remittance lines add to %s against a total of %s and a run total of %s",
			sum, challan.EPFTotal, run.Totals.EPFChallanTotal())
	}
	sum = 0
	for _, line := range challan.ESI {
		sum += line.Amount
	}
	if sum != challan.ESITotal || challan.ESITotal != run.Totals.ESIChallanTotal() {
		t.Errorf("the insurance remittance adds to %s against %s", sum, challan.ESITotal)
	}
	if challan.TDSTotal != run.Totals.TDS {
		t.Errorf("the tax remittance = %s, want %s", challan.TDSTotal, run.Totals.TDS)
	}
	if challan.Quarter == "" || challan.ESIPeriod == "" {
		t.Error("the remittance sheet does not name the quarter and the contribution period")
	}
	if len(challan.Notes) == 0 {
		t.Error("the remittance sheet carries no note about due dates")
	}
}

func TestParsePercent(t *testing.T) {
	cases := map[string]BasisPoints{"12": 1200, "0.75": 75, "3.25": 325, "12%": 1200, "": 0, "8.33": 833}
	for in, want := range cases {
		got, err := ParsePercent(in)
		if err != nil {
			t.Errorf("ParsePercent(%q): %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParsePercent(%q) = %d, want %d", in, got, want)
		}
	}
	if _, err := ParsePercent("twelve"); err == nil {
		t.Error("a word was read as a percentage")
	}
}
