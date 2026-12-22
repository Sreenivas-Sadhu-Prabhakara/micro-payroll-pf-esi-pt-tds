package payroll

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func compute(t *testing.T, m Month, inputs []MonthlyInput, employees ...Employee) RunResult {
	t.Helper()
	r, cfg := testRegister(t, employees...)
	run, err := r.Compute(cfg, m, inputs)
	if err != nil {
		t.Fatalf("computing %s: %v", m.Label(), err)
	}
	return run
}

func warned(run RunResult, words string) bool {
	return containsFold(strings.Join(run.Warnings, "\n"), words)
}

// ---------- the ceiling, 17 September 2026 ----------

func TestTheCeilingInForceOnEachDay(t *testing.T) {
	cfg := DefaultConfig().EPF
	for day, want := range map[int]Paise{16: Rupees(15000), 17: Rupees(25000)} {
		at := cfg.CeilingsOn(NewDate(2026, time.September, day))
		if at.WageCeiling != want || at.PensionWageCeiling != want || at.EDLIWageCeiling != want {
			t.Errorf("%d September 2026: %+v, want %s for all three", day, at, want)
		}
	}
}

func TestTheCeilingBeforeInAndAfterSeptember2026(t *testing.T) {
	cfg := DefaultConfig()
	e := member("A", Rupees(30000), 0, 0, 0)
	for _, c := range []struct {
		month                                      Month
		wages, employee, pension, employerPF, edli Paise
	}{
		{NewMonth(2026, time.August), Rupees(15000), Rupees(1800), Rupees(1250), Rupees(550), Rupees(75)},
		// 15,000 x 16/30 + 25,000 x 14/30 = 19,666.67.
		{NewMonth(2026, time.September), 1966667, Rupees(2360), Rupees(1638), Rupees(722), Rupees(98)},
		{NewMonth(2026, time.October), Rupees(25000), Rupees(3000), Rupees(2083), Rupees(917), Rupees(125)},
	} {
		got := ComputeEPF(cfg.EPF, e, Rupees(30000), Rupees(30000), c.month)
		if got.PFWages != c.wages || got.EPSWages != c.wages || got.EDLIWages != c.wages ||
			got.EmployeeShare != c.employee || got.EmployerPension != c.pension ||
			got.EmployerPF != c.employerPF || got.EDLI != c.edli || !got.CeilingApplied {
			t.Errorf("%s: %+v, want %+v", c.month.Label(), got, c)
		}
	}
}

// The three columns of EPFO's own illustration for September 2026, FAQ
// question 7, on wages of 20,000; the contributions here are to the rupee.
func TestEPFOIllustrationForSeptember2026(t *testing.T) {
	cfg := DefaultConfig()
	rise := NewEPFCeilingFrom
	excluded := member("A", Rupees(20000), 0, 0, 0)
	excluded.EPFFrom = rise
	fundOnly := member("B", Rupees(20000), 0, 0, 0)
	fundOnly.ContributeOnFullWage, fundOnly.EPSFrom = true, rise
	capped := member("C", Rupees(20000), 0, 0, 0)
	for _, c := range []struct {
		e                             Employee
		wages, eps                    Paise
		employee, pension, employerPF Paise
	}{
		{excluded, 933333, 933333, Rupees(1120), Rupees(777), Rupees(343)},
		{fundOnly, Rupees(20000), 933333, Rupees(2400), Rupees(777), Rupees(1623)},
		{capped, 1733333, 1733333, Rupees(2080), Rupees(1444), Rupees(636)},
	} {
		got := ComputeEPF(cfg.EPF, c.e, Rupees(20000), Rupees(20000), NewMonth(2026, time.September))
		if got.PFWages != c.wages || got.EPSWages != c.eps || got.EmployeeShare != c.employee ||
			got.EmployerPension != c.pension || got.EmployerPF != c.employerPF {
			t.Errorf("case %s: %+v, want %+v", c.e.Code, got, c)
		}
	}
	if got := ComputeEPF(cfg.EPF, excluded, Rupees(20000), Rupees(20000), august); got.Applicable || got.PFWages != 0 {
		t.Errorf("somebody taken in on 17 September contributed in August: %+v", got)
	}
}

func TestSomebodyWhoLeftBeforeTheRiseStaysOnTheOldCeiling(t *testing.T) {
	leaver := member("L", Rupees(60000), 0, 0, 0)
	leaver.LeftOn = NewDate(2026, time.September, 16)
	joiner := member("J", Rupees(60000), 0, 0, 0)
	joiner.JoinedOn = NewDate(2026, time.September, 17)
	run := compute(t, NewMonth(2026, time.September), nil, leaver, joiner)
	if got := lineFor(t, run, "L").EPF.PFWages; got != Rupees(15000) {
		t.Errorf("left on the 16th: %s, want the ceiling of 15,000", got)
	}
	if got := lineFor(t, run, "J").EPF.PFWages; got != Rupees(25000) {
		t.Errorf("joined on the 17th: %s, want the ceiling of 25,000", got)
	}
}

func TestStaffWhoMustNowBeMembersAreNamed(t *testing.T) {
	band := member("BAND", Rupees(20000), 0, 0, 0)
	band.EPFMember, band.EPSMember = false, false
	fund := member("FUND", Rupees(25000), 0, 0, 0)
	fund.EPSMember = false
	above := member("ABOVE", Rupees(25001), 0, 0, 0)
	above.EPFMember, above.EPSMember = false, false
	before := compute(t, august, nil, band, fund, above)
	if warned(before, "BAND: not in the provident fund") || warned(before, "FUND: in the provident fund but") {
		t.Errorf("August 2026 asks for members: %v", before.Warnings)
	}
	after := compute(t, NewMonth(2026, time.September), nil, band, fund, above)
	if !warned(after, "BAND: not in the provident fund") || !warned(after, "FUND: in the provident fund but") {
		t.Errorf("September 2026 does not name them: %v", after.Warnings)
	}
	if warned(after, "ABOVE") {
		t.Errorf("somebody above the new ceiling was named: %v", after.Warnings)
	}
}

func TestAMonthWithACodeAndNoMemberOwesTheFixedCharge(t *testing.T) {
	outside := member("OUT", Rupees(40000), 0, 0, 0)
	outside.EPFMember, outside.EPSMember = false, false
	r, cfg := testRegister(t, outside)
	run, err := r.Compute(cfg, august, nil)
	if err != nil {
		t.Fatal(err)
	}
	challan := BuildChallan(cfg, run)
	if run.Totals.AdminCharges != Rupees(75) || challan.EPFTotal != Rupees(75) || len(challan.EPF) != 1 {
		t.Errorf("charge %s, challan %+v; want 75.00", run.Totals.AdminCharges, challan.EPF)
	}
	r.Establishment.PFCode = ""
	if run, _ = r.Compute(cfg, august, nil); run.Totals.AdminCharges != 0 {
		t.Errorf("no provident fund code, and a charge of %s", run.Totals.AdminCharges)
	}
}

// ---------- the definition of wages, 21 November 2025 ----------

func TestTheWageDefinitionByMonth(t *testing.T) {
	// 8,000 of basic in 20,000 of pay: 12,000 excluded, 2,000 of it over half.
	e := member("W", Rupees(8000), 0, Rupees(8000), Rupees(4000))
	for _, c := range []struct {
		month         Month
		fund, insured Paise
	}{
		{NewMonth(2025, time.October), Rupees(8000), Rupees(20000)},
		{NewMonth(2025, time.November), Rupees(8000), Rupees(20000)},
		{NewMonth(2025, time.December), Rupees(10000), Rupees(10000)},
	} {
		line := lineFor(t, compute(t, c.month, nil, e), "W")
		if line.EPF.PFWages != c.fund || line.ESI.Wages != c.insured {
			t.Errorf("%s: fund on %s, insurance on %s; want %s and %s",
				c.month.Label(), line.EPF.PFWages, line.ESI.Wages, c.fund, c.insured)
		}
	}
	if !warned(compute(t, NewMonth(2025, time.November), nil, e), "21 November 2025") {
		t.Error("November 2025 does not say the definition changed inside it")
	}
}

func TestAnAllowanceOffTheExcludedListCountsAsWages(t *testing.T) {
	december := NewMonth(2025, time.December)
	e := member("S", Rupees(12000), 0, Rupees(4000), Rupees(5000))
	if run := compute(t, december, nil, e); !warned(run, "S: nobody has said") ||
		lineFor(t, run, "S").PFWagesEarned != Rupees(12000) {
		t.Errorf("unsorted allowances: %v", run.Warnings)
	}
	special := Rupees(3000)
	e.Pay.OtherAllowancesAsWages = &special
	run := compute(t, december, nil, e)
	if line := lineFor(t, run, "S"); line.EPF.PFWages != Rupees(15000) || line.ESI.Wages != Rupees(15000) {
		t.Errorf("fund on %s, insurance on %s; want 15,000", line.EPF.PFWages, line.ESI.Wages)
	}
	if warned(run, "nobody has said") {
		t.Error("the tool still asks after it has been told")
	}
	if line := lineFor(t, compute(t, NewMonth(2025, time.October), nil, e), "S"); line.EPF.PFWages != Rupees(12000) {
		t.Errorf("October 2025 counted a special allowance: %s", line.EPF.PFWages)
	}
	none := Paise(0)
	e.Pay.OtherAllowancesAsWages = &none
	if warned(compute(t, december, nil, e), "nobody has said") {
		t.Error("an answer of nought was taken for no answer")
	}
	over := Rupees(5001)
	e.Pay.OtherAllowancesAsWages = &over
	if err := e.Validate(DefaultConfig()); err == nil {
		t.Error("more of the allowances counts as wages than there is of them")
	}
}

func TestOneGoodMonthDoesNotEndInsuranceCover(t *testing.T) {
	e := member("OT", Rupees(20000), 0, 0, 0)
	extras := []MonthlyInput{{Code: "OT", Overtime: Rupees(25000), Arrears: Rupees(3000), PFEligibleExtras: Rupees(3000)}}
	now := lineFor(t, compute(t, NewMonth(2026, time.October), extras, e), "OT").ESI
	// Pay of 48,000: 23,000 counted, 25,000 of overtime, 1,000 of it over half.
	if !now.Covered || now.Wages != Rupees(24000) || now.EmployeeShare != Rupees(180) || len(now.Notes) == 0 {
		t.Errorf("October 2026: %+v, want cover on wages of 24,000", now)
	}
	then := lineFor(t, compute(t, NewMonth(2025, time.October), extras, e), "OT").ESI
	if !then.Covered || then.Wages != Rupees(48000) {
		t.Errorf("October 2025: %+v, want cover, and the contribution on all 48,000", then)
	}
}

// ---------- the Income-tax Act, 2025, 1 April 2026 ----------

func TestTaxLabelsByMonth(t *testing.T) {
	e := member("T", Rupees(1500000), 0, 0, 0)
	for _, c := range []struct {
		month      Month
		has, hasNo []string
	}{
		{NewMonth(2026, time.March), []string{"section 192", "Form 24Q", "Form 16", "206AA", "Q4 FY 2025-26"}, []string{"Form 138;"}},
		{NewMonth(2026, time.April), []string{"section 392", "Form 138", "Form 130", "397(2)", "Q1 tax year 2026-27"},
			[]string{"1961", "24Q", "206AA", "section 192"}},
	} {
		r, cfg := testRegister(t, e)
		run, err := r.Compute(cfg, c.month, nil)
		if err != nil {
			t.Fatal(err)
		}
		challan := BuildChallan(cfg, run)
		raw, _ := json.Marshal(map[string]any{"warnings": run.Warnings, "tds": challan.TDS, "notes": challan.Notes,
			"slip": run.Lines[0].Warnings, "deductions": run.Lines[0].Deductions()})
		for _, words := range c.has {
			if !strings.Contains(string(raw), words) {
				t.Errorf("%s does not say %q: %s", c.month.Label(), words, raw)
			}
		}
		for _, words := range c.hasNo {
			if strings.Contains(string(raw), words) {
				t.Errorf("%s says %q: %s", c.month.Label(), words, raw)
			}
		}
	}
}

func TestSchemeNamesByMonth(t *testing.T) {
	for month, want := range map[Month]string{
		NewMonth(2026, time.May): "1995", NewMonth(2026, time.June): "2026",
	} {
		r, cfg := testRegister(t, member("N", Rupees(10000), 0, 0, 0))
		run, _ := r.Compute(cfg, month, nil)
		if note := BuildChallan(cfg, run).EPF[2].Note; !strings.Contains(note, want) {
			t.Errorf("%s names %q, want the scheme of %s", month.Label(), note, want)
		}
	}
}

// ---------- files saved by the version before the change ----------

func savedBefore(t *testing.T) (Register, Config) {
	t.Helper()
	var r Register
	var cfg Config
	for path, into := range map[string]any{
		"../../testdata/register-before-law-update.json": &r, "../../testdata/rates-before-law-update.json": &cfg,
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, into); err != nil {
			t.Fatal(err)
		}
	}
	r.Normalise()
	cfg.Normalise()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the old rate file is refused: %v", err)
	}
	return r, cfg
}

func TestAnOldRateFileIsNamedAsOutdatedAndTakesTheNewFiguresOnRequest(t *testing.T) {
	r, cfg := savedBefore(t)
	november := NewMonth(2026, time.November)
	run, err := r.Compute(cfg, november, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := lineFor(t, run, "BAND").EPF.PFWages; got != Rupees(15000) {
		t.Errorf("the saved ceiling was changed silently: %s", got)
	}
	if !warned(run, "Your rate file has provident fund") {
		t.Errorf("the run does not say its ceiling is out of date: %v", run.Warnings)
	}
	outdated := cfg.Outdated()
	if len(outdated) != 3 || outdated[0].Since != NewEPFCeilingFrom || !strings.Contains(outdated[0].Saved, "15,000") {
		t.Fatalf("outdated = %+v", outdated)
	}

	cfg.EPF.EmployeeRateBP = 1000 // the employer's own figure stays
	cfg.TDS.Source = "my own note"
	before, _ := json.Marshal(cfg)
	now := cfg.TakeCurrentRates()
	if after, _ := json.Marshal(cfg); string(after) != string(before) {
		t.Error("taking the current rates changed the config it was asked of")
	}
	if left := now.Outdated(); len(left) != 0 {
		t.Errorf("still outdated: %+v", left)
	}
	if now.EPF.EmployeeRateBP != 1000 || now.TDS.Source != "my own note" {
		t.Error("the employer's own figures were overwritten")
	}
	if run, _ = r.Compute(now, november, nil); lineFor(t, run, "BAND").EPF.PFWages != Rupees(20000) {
		t.Error("the new ceiling is not used after it was taken")
	}
	if len(DefaultConfig().Outdated()) != 0 {
		t.Errorf("a new rate file is called outdated: %+v", DefaultConfig().Outdated())
	}
}

func TestARateFileAlreadyOn25000ForEveryMonthIsSplitByDate(t *testing.T) {
	_, cfg := savedBefore(t)
	cfg.EPF.WageCeiling, cfg.EPF.PensionWageCeiling, cfg.EPF.EDLIWageCeiling = Rupees(25000), Rupees(25000), Rupees(25000)
	if !cfg.EPF.ceilingsOutdated() {
		t.Fatal("25,000 before 17 September 2026 was accepted")
	}
	now := cfg.TakeCurrentRates().EPF
	if !reflect.DeepEqual(now.CeilingsFrom, DefaultConfig().EPF.CeilingsFrom) || now.WageCeiling != Rupees(15000) {
		t.Errorf("ceilings after: %+v", now)
	}
}

func TestPostedMonthsKeepTheirFiguresAndAreNamed(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/register-before-law-update.json")
	if err != nil {
		t.Fatal(err)
	}
	r, cfg := savedBefore(t)
	saved, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	// Every value in the old file is in the file as it is written now.
	var was, is any
	if json.Unmarshal(raw, &was) != nil || json.Unmarshal(saved, &is) != nil {
		t.Fatal("not JSON")
	}
	sameValues(t, "register", was, is)

	got := r.OutdatedPosts(cfg)
	want := []OutdatedPost{
		{Month: august, Codes: []string{"HRA"}},
		{Month: NewMonth(2026, time.October), Codes: []string{"BAND", "HRA", "TAX"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("posted on old figures: %+v, want %+v", got, want)
	}

	// Run again on the current rules, nothing is left to name.
	if _, err := r.Unpost(august); err != nil {
		t.Fatal(err)
	}
	for _, m := range []Month{august, NewMonth(2026, time.September), NewMonth(2026, time.October)} {
		if _, err := r.Post(cfg.TakeCurrentRates(), m, nil, m.Last()); err != nil {
			t.Fatal(err)
		}
	}
	if left := r.OutdatedPosts(cfg); len(left) != 0 {
		t.Errorf("months posted on the current rules are named: %+v", left)
	}
}

// Months posted by the version before the change: who is named, and who is not.
func TestWhoIsNamedInAMonthPostedBeforeTheChange(t *testing.T) {
	_, old := savedBefore(t)
	left := member("LEFT", Rupees(50000), 0, 0, 0) // 16,666.67 for ten days, rightly on 15,000
	left.LeftOn = NewDate(2026, time.September, 10)
	out := member("OUT", Rupees(20000), 0, 0, 0)
	out.EPFMember, out.EPSMember = false, false
	above := member("ABOVE", Rupees(26000), 0, 0, 0) // 23,400 with three unpaid days, and still above
	above.EPFMember, above.EPSMember = false, false
	r, _ := testRegister(t, left, out, above)
	september, october := NewMonth(2026, time.September), NewMonth(2026, time.October)
	for _, m := range []Month{august, september} {
		if _, err := r.Post(old, m, []MonthlyInput{{Code: "ABOVE", LOPDays: 3}}, m.Last()); err != nil {
			t.Fatal(err)
		}
	}
	want := []OutdatedPost{{Month: september, Codes: []string{"OUT"}}}
	if got := r.OutdatedPosts(DefaultConfig()); !reflect.DeepEqual(got, want) {
		t.Errorf("named: %+v, want %+v", got, want)
	}
	run, err := r.Compute(DefaultConfig(), october, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !warned(run, "does not change the months already posted, September 2026:") {
		t.Errorf("October does not say September is still owed: %v", run.Warnings)
	}
	// The remittance sheet of the posted month may state the rule, not claim it was used.
	posted, _ := r.PostedRunFor(september)
	if notes := strings.Join(BuildChallan(DefaultConfig(), posted.Result).Notes, " "); strings.Contains(notes, "worked out in two") {
		t.Errorf("figures on one ceiling are called two: %s", notes)
	}
}

// The higher limit for a disability decides whether somebody was wrongly left out.
func TestADisabledEmployeeLeftOutOfInsuranceIsNamed(t *testing.T) {
	_, old := savedBefore(t)
	disabled := member("DIS", Rupees(22000), 0, Rupees(5000), 0)
	disabled.HasDisability = true
	r, _ := testRegister(t, disabled, member("ABLE", Rupees(22000), 0, Rupees(5000), 0))
	if _, err := r.Post(old, august, nil, august.Last()); err != nil {
		t.Fatal(err)
	}
	// The saved payslip of the version before carried no note on wages, and held the limit against all the pay.
	for i := range r.Runs[0].Result.Lines {
		line := &r.Runs[0].Result.Lines[i]
		line.WageNotes, line.ESI = nil, ESIResult{Wages: Rupees(27000)}
	}
	want := []OutdatedPost{{Month: august, Codes: []string{"DIS"}}}
	if got := r.OutdatedPosts(DefaultConfig()); !reflect.DeepEqual(got, want) {
		t.Errorf("named: %+v, want %+v", got, want)
	}
}

func TestTheEmployersPensionLimitIsSaidNotToBeChecked(t *testing.T) {
	e := member("A", Rupees(150000), 0, 0, 0)
	e.Declarations.EmployerNPSMonthly = Rupees(50000)
	line := lineFor(t, compute(t, NewMonth(2026, time.April), nil, e), "A")
	if notes := strings.Join(line.Tax.Notes, " "); !strings.Contains(notes, "14 per cent of salary") {
		t.Errorf("nothing says the limit is unchecked: %q", notes)
	}
}

func TestAPayslipSaysWhichCeilingItIsOn(t *testing.T) {
	e := member("A", Rupees(20000), 0, 0, 0)
	for m, want := range map[Month]string{
		august:                         "above the ceiling of 15,000.00",
		NewMonth(2026, time.September): "15,000.00 for 16 days, then 25,000.00 for 14 days",
		NewMonth(2026, time.October):   "within the ceiling of 25,000.00",
	} {
		if notes := strings.Join(lineFor(t, compute(t, m, nil, e), "A").EPF.Notes, " "); !strings.Contains(notes, want) {
			t.Errorf("%s: %q does not say %q", m.Label(), notes, want)
		}
	}
}

func sameValues(t *testing.T, path string, was, is any) {
	t.Helper()
	switch old := was.(type) {
	case map[string]any:
		now, _ := is.(map[string]any)
		for key, value := range old {
			sameValues(t, path+"."+key, value, now[key])
		}
	case []any:
		now, _ := is.([]any)
		if len(now) != len(old) {
			t.Errorf("%s: %d entries, now %d", path, len(old), len(now))
			return
		}
		for i := range old {
			sameValues(t, path, old[i], now[i])
		}
	default:
		if !reflect.DeepEqual(was, is) {
			t.Errorf("%s: was %v, now %v", path, was, is)
		}
	}
}

func TestTheNewStaffColumnsSurviveASpreadsheet(t *testing.T) {
	e := member("CSV2", Rupees(20000), 0, 0, Rupees(5000))
	special := Rupees(1200)
	e.Pay.OtherAllowancesAsWages, e.EPFFrom, e.EPSFrom = &special, NewEPFCeilingFrom, NewEPFCeilingFrom
	r, _ := testRegister(t, e, member("PLAIN", Rupees(9000), 0, 0, 0))
	var buf strings.Builder
	if err := WriteEmployeesCSV(&buf, r); err != nil {
		t.Fatal(err)
	}
	back, warnings, err := ReadEmployeesCSV(strings.NewReader(buf.String()))
	if err != nil || len(warnings) != 0 {
		t.Fatalf("%v %v", err, warnings)
	}
	if !reflect.DeepEqual(back, r.Employees) {
		t.Errorf("changed in the round trip:\n got %+v\nwant %+v", back, r.Employees)
	}
}
