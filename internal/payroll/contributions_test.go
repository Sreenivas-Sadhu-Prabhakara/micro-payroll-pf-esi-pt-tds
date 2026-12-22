package payroll

import (
	"testing"
	"time"
)

// member is an ordinary employee: in the provident fund and the pension
// scheme, coverable for state insurance, nothing unusual.
func member(code string, basic, da, hra, other Paise) Employee {
	return Employee{
		Code: code, Name: code + " Name", EPFMember: true, EPSMember: true,
		Pay: Pay{Basic: basic, DearnessAllowance: da, HouseRentAllowance: hra, OtherAllowances: other},
	}
}

// august is the last whole month under the ceiling of 15,000.
var august = NewMonth(2026, time.August)

// ---------- provident fund ----------

func TestEPFCeilingSplitsTheEmployerShare(t *testing.T) {
	cfg := DefaultConfig()
	e := member("A", Rupees(20000), 0, 0, 0)
	got := ComputeEPF(cfg.EPF, e, Rupees(20000), Rupees(20000), august)

	if !got.Applicable {
		t.Fatalf("not applicable: %s", got.Reason)
	}
	if !got.CeilingApplied {
		t.Error("wages of 20,000 against a ceiling of 15,000 did not report the ceiling")
	}
	want := map[string]Paise{
		"wage base":             Rupees(15000),
		"employee":              Rupees(1800),
		"employer total":        Rupees(1800),
		"pension":               Rupees(1250), // 8.33% of 15,000 = 1,249.50, rounded to the nearest rupee
		"fund (the difference)": Rupees(550),
		"deposit insurance":     Rupees(75), // 0.5% of 15,000
	}
	check := map[string]Paise{
		"wage base":             got.PFWages,
		"employee":              got.EmployeeShare,
		"employer total":        got.EmployerTotal,
		"pension":               got.EmployerPension,
		"fund (the difference)": got.EmployerPF,
		"deposit insurance":     got.EDLI,
	}
	for label, wanted := range want {
		if check[label] != wanted {
			t.Errorf("%s = %s, want %s", label, check[label], wanted)
		}
	}
	if got.EmployerPF+got.EmployerPension != got.EmployerTotal {
		t.Error("the employer's share does not add up to the fund plus the pension")
	}
}

func TestEPFBelowTheCeilingUsesTheWholeWage(t *testing.T) {
	cfg := DefaultConfig()
	e := member("B", Rupees(10000), 0, 0, 0)
	got := ComputeEPF(cfg.EPF, e, Rupees(10000), Rupees(10000), august)
	if got.CeilingApplied {
		t.Error("the ceiling was applied to a wage below it")
	}
	if got.EmployeeShare != Rupees(1200) || got.EmployerPension != Rupees(833) || got.EmployerPF != Rupees(367) {
		t.Errorf("employee %s, pension %s, fund %s — want 1,200.00 / 833.00 / 367.00",
			got.EmployeeShare, got.EmployerPension, got.EmployerPF)
	}
}

func TestEPFOnTheWholeWageByAgreement(t *testing.T) {
	cfg := DefaultConfig()
	e := member("C", Rupees(30000), 0, 0, 0)
	e.ContributeOnFullWage = true
	got := ComputeEPF(cfg.EPF, e, Rupees(30000), Rupees(30000), august)
	if got.PFWages != Rupees(30000) {
		t.Errorf("wage base = %s, want the whole 30,000", got.PFWages)
	}
	if got.EmployeeShare != Rupees(3600) {
		t.Errorf("employee share = %s, want 3,600.00", got.EmployeeShare)
	}
	// The pension wage keeps its own ceiling even then.
	if got.EPSWages != Rupees(15000) || got.EmployerPension != Rupees(1250) {
		t.Errorf("pension wage %s, pension %s — the pension ceiling should still bite",
			got.EPSWages, got.EmployerPension)
	}
	if got.EmployerPF != got.EmployerTotal-got.EmployerPension {
		t.Error("the fund credit is not the employer's share less the pension share")
	}
}

func TestEPFWithoutPensionMembershipPutsItAllInTheFund(t *testing.T) {
	cfg := DefaultConfig()
	e := member("D", Rupees(12000), 0, 0, 0)
	e.EPSMember = false
	got := ComputeEPF(cfg.EPF, e, Rupees(12000), Rupees(12000), august)
	if got.EmployerPension != 0 {
		t.Errorf("pension share = %s for a non-member", got.EmployerPension)
	}
	if got.EmployerPF != Rupees(1440) {
		t.Errorf("fund credit = %s, want the whole 1,440.00", got.EmployerPF)
	}
}

func TestVoluntaryProvidentFundComesFromTheEmployeeOnly(t *testing.T) {
	cfg := DefaultConfig()
	e := member("E", Rupees(15000), 0, 0, 0)
	e.VoluntaryPFRateBP = 500 // five per cent
	got := ComputeEPF(cfg.EPF, e, Rupees(15000), Rupees(15000), august)
	if got.VoluntaryShare != Rupees(750) {
		t.Errorf("voluntary share = %s, want 750.00", got.VoluntaryShare)
	}
	if got.EmployerTotal != Rupees(1800) {
		t.Errorf("the employer's share moved to %s when voluntary fund was added", got.EmployerTotal)
	}
	if got.EmployeeTotal() != Rupees(2550) {
		t.Errorf("the employee's total = %s, want 2,550.00", got.EmployeeTotal())
	}
}

func TestEPFNotApplicableWhenSwitchedOffOrNotAMember(t *testing.T) {
	cfg := DefaultConfig()
	off := cfg.EPF
	off.Enabled = false
	if got := ComputeEPF(off, member("F", Rupees(10000), 0, 0, 0), Rupees(10000), Rupees(10000), august); got.Applicable {
		t.Error("the fund was computed with the scheme switched off")
	}
	e := member("G", Rupees(10000), 0, 0, 0)
	e.EPFMember, e.EPSMember = false, false
	if got := ComputeEPF(cfg.EPF, e, Rupees(10000), Rupees(10000), august); got.Applicable || got.Reason == "" {
		t.Error("a non-member was given a contribution, or no reason was given")
	}
}

func TestAdminChargesUseTheMonthlyMinimum(t *testing.T) {
	cfg := DefaultConfig()
	charge, _, note := AdminCharges(cfg.EPF, Rupees(15000), 1, true)
	if charge != Rupees(500) {
		t.Errorf("charge on 15,000 of wages = %s, want the 500.00 minimum", charge)
	}
	if note == "" {
		t.Error("the minimum took over and nothing said so")
	}
	charge, _, note = AdminCharges(cfg.EPF, Rupees(200000), 10, true)
	if charge != Rupees(1000) {
		t.Errorf("charge on 200,000 of wages = %s, want 1,000.00", charge)
	}
	if note != "" {
		t.Errorf("the rate applied and a minimum note was still produced: %s", note)
	}
	if charge, _, note := AdminCharges(cfg.EPF, 0, 0, true); charge != Rupees(75) || note == "" {
		t.Errorf("charge with a code and no contributing member = %s, want 75.00 and a note", charge)
	}
	if charge, _, _ := AdminCharges(cfg.EPF, 0, 0, false); charge != 0 {
		t.Errorf("charge with no provident fund code = %s, want nought", charge)
	}
	cfg.EPF.AdminChargesNoMembers = nil
	if charge, _, note := AdminCharges(cfg.EPF, 0, 0, true); charge != 0 || !containsFold(note, "still owes") {
		t.Errorf("a rate file without the figure gave %s and %q; it has to say a charge is owed", charge, note)
	}
}

// ---------- state insurance ----------

func TestESICoverageTurnsOnTheWageLimit(t *testing.T) {
	cfg := DefaultConfig()
	e := member("H", Rupees(20000), 0, 0, 0)

	covered := ComputeESI(cfg.ESI, e, Rupees(20000), Rupees(20000), NewMonth(2026, time.April), false)
	if !covered.Covered {
		t.Fatalf("20,000 is under the 21,000 limit but was not covered: %s", covered.Reason)
	}
	if covered.EmployeeShare != Rupees(150) || covered.EmployerShare != Rupees(650) {
		t.Errorf("employee %s, employer %s — want 150.00 / 650.00",
			covered.EmployeeShare, covered.EmployerShare)
	}

	// Exactly at the limit is covered; a rupee over is not.
	if at := ComputeESI(cfg.ESI, e, Rupees(21000), Rupees(21000), NewMonth(2026, time.April), false); !at.Covered {
		t.Error("a wage exactly at the limit was not covered")
	}
	over := ComputeESI(cfg.ESI, e, Rupees(21001), Rupees(21001), NewMonth(2026, time.April), false)
	if over.Covered {
		t.Error("a wage above the limit was covered with no earlier coverage in the period")
	}
	if over.Reason == "" {
		t.Error("coverage was refused with no reason")
	}
}

func TestESIContinuesToTheEndOfTheContributionPeriod(t *testing.T) {
	cfg := DefaultConfig()
	e := member("I", Rupees(21000), 0, 0, 0)
	// A rise in July, having been covered in April, May and June.
	got := ComputeESI(cfg.ESI, e, Rupees(26000), Rupees(26000), NewMonth(2026, time.July), true)
	if !got.Covered || !got.ContinuedThroughPeriod {
		t.Fatalf("coverage did not continue through the period: covered=%v reason=%q",
			got.Covered, got.Reason)
	}
	if got.Wages != Rupees(26000) {
		t.Errorf("contribution wages = %s; a covered employee contributes on the whole wage", got.Wages)
	}
	if got.EmployerShare != Rupees(845) { // 3.25% of 26,000
		t.Errorf("employer share = %s, want 845.00", got.EmployerShare)
	}

	// The next contribution period starts clean.
	fresh := ComputeESI(cfg.ESI, e, Rupees(26000), Rupees(26000), NewMonth(2026, time.October), false)
	if fresh.Covered {
		t.Error("coverage carried into the next contribution period")
	}

	off := cfg.ESI
	off.ContinueThroughPeriod = false
	if stop := ComputeESI(off, e, Rupees(26000), Rupees(26000), NewMonth(2026, time.July), true); stop.Covered {
		t.Error("continuation was switched off in the config and coverage continued anyway")
	}
}

func TestESIExemptsTheLowestPaidFromTheirOwnShare(t *testing.T) {
	cfg := DefaultConfig()
	e := member("J", Rupees(4576), 0, 0, 0)
	// 4,576 over 26 days, whatever the length of the month, is exactly 176 a day.
	got := ComputeESI(cfg.ESI, e, Rupees(4576), Rupees(4576), NewMonth(2026, time.May), false)
	if !got.Covered || !got.EmployeeExempt {
		t.Fatalf("covered=%v exempt=%v, want both: %s", got.Covered, got.EmployeeExempt, got.Reason)
	}
	if got.EmployeeShare != 0 {
		t.Errorf("an exempt employee paid %s", got.EmployeeShare)
	}
	if got.EmployerShare != Rupees(149) { // 3.25% of 4,576 = 148.72, rounded up
		t.Errorf("employer share = %s, want 149.00 — the employer's share is still payable", got.EmployerShare)
	}

	// A rupee more is above it: 0.75% of 4,577 = 34.33, rounded up.
	paying := ComputeESI(cfg.ESI, e, Rupees(4577), Rupees(4577), NewMonth(2026, time.April), false)
	if paying.EmployeeExempt || paying.EmployeeShare != Rupees(35) {
		t.Errorf("exempt=%v share=%s, want not exempt and 35.00", paying.EmployeeExempt, paying.EmployeeShare)
	}
}

// The limit and the exemption are both held against a full month's wages, so a
// month cut short by unpaid days or a late start changes neither.
func TestAShortMonthChangesNeitherInsuranceCoverNorTheExemption(t *testing.T) {
	above := member("ABOVE", Rupees(24000), 0, 0, 0)
	joiner := member("JOINER", Rupees(15000), 0, 0, 0)
	joiner.JoinedOn = NewDate(2026, time.October, 23)
	for _, m := range []Month{NewMonth(2025, time.October), NewMonth(2026, time.October)} {
		run := compute(t, m, []MonthlyInput{{Code: "ABOVE", LOPDays: 6}}, above, joiner)
		if got := lineFor(t, run, "ABOVE").ESI; got.Covered || got.EmployeeShare != 0 {
			t.Errorf("%s: wages of 24,000 a month came into cover through six unpaid days: %+v", m.Label(), got)
		}
		if m.Year != 2026 {
			continue
		}
		// Nine days of 15,000 is 4,354.84; 0.75% is 32.66, rounded up.
		if got := lineFor(t, run, "JOINER").ESI; !got.Covered || got.EmployeeExempt || got.EmployeeShare != Rupees(33) {
			t.Errorf("a late start made somebody on 15,000 a month exempt: %+v", got)
		}
	}
}

func TestESIHigherLimitForAnEmployeeWithADisability(t *testing.T) {
	cfg := DefaultConfig()
	e := member("K", Rupees(24000), 0, 0, 0)
	e.HasDisability = true
	got := ComputeESI(cfg.ESI, e, Rupees(24000), Rupees(24000), NewMonth(2026, time.April), false)
	if !got.Covered {
		t.Fatalf("24,000 is under the higher limit of 25,000 but was not covered: %s", got.Reason)
	}
	e.HasDisability = false
	if plain := ComputeESI(cfg.ESI, e, Rupees(24000), Rupees(24000), NewMonth(2026, time.April), false); plain.Covered {
		t.Error("the higher limit was applied to an employee not marked as having a disability")
	}
}

func TestESIExcludedInTheRegister(t *testing.T) {
	cfg := DefaultConfig()
	e := member("L", Rupees(10000), 0, 0, 0)
	e.ExcludeFromESI = true
	if got := ComputeESI(cfg.ESI, e, Rupees(10000), Rupees(10000), NewMonth(2026, time.April), false); got.Covered {
		t.Error("an employee marked as not coverable was covered")
	}
}

// ---------- professional tax ----------

func flatSchedule() PTSchedule {
	return PTSchedule{
		Label: "test",
		Slabs: []PTSlab{
			{UpTo: Rupees(15000), Amount: 0},
			{UpTo: Rupees(25000), Amount: Rupees(150)},
			{UpTo: 0, Amount: Rupees(200), AdjustMonthAmount: Rupees(300)},
		},
		AdjustMonth: int(time.February),
	}
}

func TestProfessionalTaxBands(t *testing.T) {
	cfg := DefaultConfig()
	e := member("M", Rupees(30000), 0, 0, 0)
	schedule := flatSchedule()
	april := NewMonth(2026, time.April)

	cases := []struct {
		wage Paise
		want Paise
		band int
	}{
		{Rupees(9000), 0, 1},
		{Rupees(15000), 0, 1},
		{Rupees(15001), Rupees(150), 2},
		{Rupees(25000), Rupees(150), 2},
		{Rupees(25001), Rupees(200), 3},
		{Rupees(90000), Rupees(200), 3},
	}
	for _, c := range cases {
		got := ComputeProfessionalTax(cfg.PT, "test", schedule, true, e, c.wage, april, 0)
		if got.Amount != c.want {
			t.Errorf("a wage of %s pays %s, want %s", c.wage, got.Amount, c.want)
		}
		if got.BandIndex != c.band {
			t.Errorf("a wage of %s fell in band %d, want %d", c.wage, got.BandIndex, c.band)
		}
	}
}

func TestProfessionalTaxAdjustmentMonth(t *testing.T) {
	cfg := DefaultConfig()
	e := member("N", Rupees(30000), 0, 0, 0)
	schedule := flatSchedule()

	february := ComputeProfessionalTax(cfg.PT, "test", schedule, true, e, Rupees(30000),
		NewMonth(2027, time.February), 0)
	if february.Amount != Rupees(300) || !february.AdjustMonth {
		t.Errorf("February = %s (adjust=%v), want 300.00 and the adjustment flag",
			february.Amount, february.AdjustMonth)
	}
	march := ComputeProfessionalTax(cfg.PT, "test", schedule, true, e, Rupees(30000),
		NewMonth(2027, time.March), 0)
	if march.Amount != Rupees(200) || march.AdjustMonth {
		t.Errorf("March = %s (adjust=%v), want 200.00 and no flag", march.Amount, march.AdjustMonth)
	}
}

func TestProfessionalTaxStopsAtTheConstitutionalCeiling(t *testing.T) {
	cfg := DefaultConfig()
	e := member("O", Rupees(30000), 0, 0, 0)
	schedule := flatSchedule()
	month := NewMonth(2027, time.March)

	got := ComputeProfessionalTax(cfg.PT, "test", schedule, true, e, Rupees(30000), month, Rupees(2400))
	if got.Amount != Rupees(100) || !got.CapApplied {
		t.Errorf("with 2,400 already paid the month gave %s (capped=%v), want 100.00 and the cap",
			got.Amount, got.CapApplied)
	}
	full := ComputeProfessionalTax(cfg.PT, "test", schedule, true, e, Rupees(30000), month, Rupees(2500))
	if full.Amount != 0 {
		t.Errorf("with the whole 2,500 already paid the month gave %s, want nought", full.Amount)
	}
}

func TestProfessionalTaxWithNoScheduleDeductsNothingAndSaysWhy(t *testing.T) {
	cfg := DefaultConfig()
	e := member("P", Rupees(30000), 0, 0, 0)
	got := ComputeProfessionalTax(cfg.PT, "", PTSchedule{}, false, e, Rupees(30000),
		NewMonth(2026, time.April), 0)
	if got.Amount != 0 || got.Applicable {
		t.Errorf("professional tax was deducted with no schedule: %s", got.Amount)
	}
	if got.Reason == "" {
		t.Error("no reason was given for deducting nothing")
	}
	e.ExcludeFromPT = true
	if ex := ComputeProfessionalTax(cfg.PT, "test", flatSchedule(), true, e, Rupees(30000),
		NewMonth(2026, time.April), 0); ex.Amount != 0 {
		t.Errorf("an exempt employee paid %s", ex.Amount)
	}
}
