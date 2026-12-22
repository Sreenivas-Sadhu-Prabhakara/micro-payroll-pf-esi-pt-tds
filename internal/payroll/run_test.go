package payroll

import (
	"strings"
	"testing"
	"time"
)

func testRegister(t *testing.T, employees ...Employee) (*Register, Config) {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Normalise()
	cfg.PT.StateKey = "example-flat"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the shipped config does not validate: %v", err)
	}
	r := New()
	r.Establishment = Establishment{
		Name: "Test Works", PFCode: "KN/BNG/0000000/000", ESICCode: "00000000000000000",
		TAN: "BLRT12345E", PAN: "AABCT1234H", State: "Karnataka",
	}
	for _, e := range employees {
		if _, err := r.Put(cfg, e); err != nil {
			t.Fatalf("putting %s on the register: %v", e.Code, err)
		}
	}
	return r, cfg
}

func lineFor(t *testing.T, run RunResult, code string) Payslip {
	t.Helper()
	for _, line := range run.Lines {
		if line.Code == code {
			return line
		}
	}
	t.Fatalf("no payslip for %s in %s; skipped: %+v", code, run.MonthLabel, run.Skipped)
	return Payslip{}
}

func TestAMonthEndToEnd(t *testing.T) {
	e := member("RAJ", Rupees(15000), 0, Rupees(7000), Rupees(8000))
	e.PAN = "ABCDE1234F"
	e.UAN = "100000000001"
	e.ESICNumber = "1234567890"
	r, cfg := testRegister(t, e)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	line := lineFor(t, run, "RAJ")

	if line.GrossEarned != Rupees(30000) {
		t.Errorf("gross = %s, want 30,000", line.GrossEarned)
	}
	if line.PFWagesEarned != Rupees(15000) {
		t.Errorf("provident fund wages = %s, want 15,000 — house rent allowance is an "+
			"excluded item", line.PFWagesEarned)
	}
	if line.EPF.EmployeeShare != Rupees(1800) || line.EPF.EmployerPension != Rupees(1250) ||
		line.EPF.EmployerPF != Rupees(550) || line.EPF.EDLI != Rupees(75) {
		t.Errorf("fund figures: employee %s, pension %s, fund %s, insurance %s",
			line.EPF.EmployeeShare, line.EPF.EmployerPension, line.EPF.EmployerPF, line.EPF.EDLI)
	}
	// Exactly half the pay is excluded, so nothing is added back; wages of 15,000
	// are under the insurance limit although the gross of 30,000 is not.
	if !line.ESI.Covered || line.ESI.Wages != Rupees(15000) ||
		line.ESI.EmployeeShare != Rupees(113) || line.ESI.EmployerShare != Rupees(488) {
		t.Errorf("state insurance on wages of 15,000: %+v, want 113 and 488", line.ESI)
	}
	if line.PT.Amount != Rupees(200) {
		t.Errorf("professional tax = %s, want 200 under the selected example schedule", line.PT.Amount)
	}
	// 30,000 a month is 3,60,000 a year; the new regime's standard deduction
	// leaves 2,85,000, which is under the first slab.
	if line.Tax.ThisMonth != 0 {
		t.Errorf("tax deducted = %s on a salary of 3,60,000 a year", line.Tax.ThisMonth)
	}
	if line.TotalDeductions != Rupees(2113) {
		t.Errorf("deductions = %s, want 2,113 — 1,800 of fund, 113 of insurance and 200 of professional tax",
			line.TotalDeductions)
	}
	if line.NetPay != Rupees(27887) {
		t.Errorf("net = %s, want 27,887", line.NetPay)
	}
	if line.EmployerStatCost != Rupees(2363) {
		t.Errorf("the employer's statutory cost = %s, want 2,363", line.EmployerStatCost)
	}
	if run.Totals.AdminCharges != Rupees(500) {
		t.Errorf("administrative charge = %s, want the 500 monthly minimum", run.Totals.AdminCharges)
	}
	if got := run.Totals.EPFChallanTotal(); got != Rupees(4175) {
		t.Errorf("the fund remittance = %s, want 4,175", got)
	}
}

func TestStateInsuranceAndTaxInOneRun(t *testing.T) {
	low := member("LOW", Rupees(8000), Rupees(2000), 0, Rupees(2000))
	low.UAN, low.ESICNumber = "100000000002", "1234567891"
	high := member("HIGH", Rupees(80000), 0, Rupees(40000), Rupees(30000))
	high.PAN, high.UAN = "ABCDE1234F", "100000000003"
	r, cfg := testRegister(t, low, high)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}

	lowLine := lineFor(t, run, "LOW")
	if !lowLine.ESI.Covered {
		t.Fatalf("a gross of 12,000 was not covered: %s", lowLine.ESI.Reason)
	}
	// Wages are the 10,000 of basic and dearness allowance, not the 12,000 paid.
	if lowLine.ESI.EmployeeShare != Rupees(75) || lowLine.ESI.EmployerShare != Rupees(325) {
		t.Errorf("insurance: employee %s, employer %s — want 75 and 325",
			lowLine.ESI.EmployeeShare, lowLine.ESI.EmployerShare)
	}
	// The fund wage is basic plus dearness allowance: 10,000.
	if lowLine.EPF.EmployeeShare != Rupees(1200) {
		t.Errorf("fund share = %s, want 1,200 on wages of 10,000", lowLine.EPF.EmployeeShare)
	}

	highLine := lineFor(t, run, "HIGH")
	// 1,50,000 a month is 18,00,000; less the 75,000 standard deduction,
	// 17,25,000. Tax 1,45,000 plus 4% cess is 1,50,800, over twelve months.
	if highLine.Tax.TotalIncome != Rupees(1725000) {
		t.Fatalf("total income = %s, want 17,25,000", highLine.Tax.TotalIncome)
	}
	if highLine.Tax.TotalTax != Rupees(150800) {
		t.Fatalf("the year's tax = %s, want 1,50,800", highLine.Tax.TotalTax)
	}
	if highLine.Tax.ThisMonth != Rupees(12567) {
		t.Errorf("this month's tax = %s, want 12,567", highLine.Tax.ThisMonth)
	}

	if run.Totals.Headcount != 2 || run.Totals.ESICovered != 1 || run.Totals.PFMembers != 2 {
		t.Errorf("totals: %d on the payroll, %d insured, %d in the fund",
			run.Totals.Headcount, run.Totals.ESICovered, run.Totals.PFMembers)
	}
	if run.Totals.TDS != highLine.Tax.ThisMonth {
		t.Errorf("the month's tax total = %s", run.Totals.TDS)
	}
}

func TestPartMonthAndLossOfPayAreProRated(t *testing.T) {
	joiner := member("NEW", Rupees(30000), 0, 0, 0)
	joiner.JoinedOn = NewDate(2026, time.April, 16) // fifteen of April's thirty days
	absent := member("ABS", Rupees(30000), 0, 0, 0)
	r, cfg := testRegister(t, joiner, absent)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), []MonthlyInput{
		{Code: "ABS", LOPDays: 3},
	})
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}

	newLine := lineFor(t, run, "NEW")
	if newLine.PaidDays != 15 || newLine.GrossEarned != Rupees(15000) {
		t.Errorf("a joiner on the sixteenth earned %s over %d days, want 15,000 over 15",
			newLine.GrossEarned, newLine.PaidDays)
	}
	if !newLine.PartMonth || len(newLine.Warnings) == 0 {
		t.Error("a part month was not flagged")
	}

	absLine := lineFor(t, run, "ABS")
	if absLine.PaidDays != 27 || absLine.GrossEarned != Rupees(27000) {
		t.Errorf("three days of loss of pay left %s over %d days, want 27,000 over 27",
			absLine.GrossEarned, absLine.PaidDays)
	}
	// The fund wage is still capped at the ceiling: a gross of 27,000 is above it.
	if absLine.EPF.PFWages != Rupees(15000) || !absLine.EPF.CeilingApplied {
		t.Errorf("the fund wage after loss of pay = %s (capped=%v), want the 15,000 ceiling",
			absLine.EPF.PFWages, absLine.EPF.CeilingApplied)
	}
}

func TestSomebodyWhoHasLeftIsSkippedWithAReason(t *testing.T) {
	gone := member("OUT", Rupees(20000), 0, 0, 0)
	gone.LeftOn = NewDate(2026, time.March, 31)
	future := member("SOON", Rupees(20000), 0, 0, 0)
	future.JoinedOn = NewDate(2026, time.June, 1)
	r, cfg := testRegister(t, gone, future)

	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	if len(run.Lines) != 0 {
		t.Fatalf("%d payslips were produced for a month nobody was on the payroll", len(run.Lines))
	}
	if len(run.Skipped) != 2 {
		t.Fatalf("%d skipped, want 2: %+v", len(run.Skipped), run.Skipped)
	}
	for _, skip := range run.Skipped {
		if skip.Reason == "" {
			t.Errorf("%s was skipped with no reason", skip.Code)
		}
	}
}

func TestPostingFreezesAMonthAndFeedsTheNext(t *testing.T) {
	e := member("YTD", Rupees(100000), 0, Rupees(30000), Rupees(20000))
	e.PAN, e.UAN = "ABCDE1234F", "100000000004"
	r, cfg := testRegister(t, e)
	today := NewDate(2026, time.May, 2)

	april, err := r.Post(cfg, NewMonth(2026, time.April), nil, today)
	if err != nil {
		t.Fatalf("posting April: %v", err)
	}
	if !april.Posted || april.PostedOn != today {
		t.Error("the posted run did not record that it was posted")
	}

	// April cannot be posted twice, and March cannot be slipped in behind it.
	if _, err := r.Post(cfg, NewMonth(2026, time.April), nil, today); err == nil {
		t.Error("April was posted a second time")
	}
	if _, err := r.Post(cfg, NewMonth(2026, time.March), nil, today); err == nil {
		t.Error("a month before the last posted one was accepted")
	}

	ytd := r.YTDFor("YTD", NewMonth(2026, time.May))
	aprilLine := lineFor(t, april, "YTD")
	if ytd.Salary != aprilLine.TaxableEarnings || ytd.TDS != aprilLine.Tax.ThisMonth {
		t.Errorf("year to date: salary %s, tax %s — want April's %s and %s",
			ytd.Salary, ytd.TDS, aprilLine.TaxableEarnings, aprilLine.Tax.ThisMonth)
	}
	if ytd.ProfessionalTax != aprilLine.PT.Amount {
		t.Errorf("professional tax to date = %s, want %s", ytd.ProfessionalTax, aprilLine.PT.Amount)
	}

	may, err := r.Compute(cfg, NewMonth(2026, time.May), nil)
	if err != nil {
		t.Fatalf("computing May: %v", err)
	}
	mayLine := lineFor(t, may, "YTD")
	if mayLine.Tax.SalaryPaidSoFar != aprilLine.TaxableEarnings {
		t.Errorf("May's projection starts from %s, want April's %s",
			mayLine.Tax.SalaryPaidSoFar, aprilLine.TaxableEarnings)
	}
	if mayLine.Tax.DeductedSoFar != aprilLine.Tax.ThisMonth {
		t.Errorf("May credits %s of tax already deducted, want %s",
			mayLine.Tax.DeductedSoFar, aprilLine.Tax.ThisMonth)
	}
	if mayLine.Tax.MonthsRemaining != 11 {
		t.Errorf("May has %d months remaining, want 11", mayLine.Tax.MonthsRemaining)
	}
	// A steady salary gives a steady deduction either side of the rise.
	if mayLine.Tax.ThisMonth != aprilLine.Tax.ThisMonth {
		t.Errorf("a steady salary gave %s in April and %s in May",
			aprilLine.Tax.ThisMonth, mayLine.Tax.ThisMonth)
	}
}

func TestProfessionalTaxCapHoldsAcrossThePostedYear(t *testing.T) {
	e := member("CAP", Rupees(40000), 0, 0, 0)
	e.PAN = "ABCDE1234F"
	r, cfg := testRegister(t, e)
	// The example schedule charges 200 a month, which reaches the Article
	// 276(2) ceiling of 2,500 after twelve and a half months — so the twelfth
	// and thirteenth months are where the cap shows.
	cfg.PT.AnnualCeiling = Rupees(500)

	var deducted Paise
	for i, month := range (FinancialYear{StartYear: 2026}).Months()[:4] {
		run, err := r.Post(cfg, month, nil, month.Last())
		if err != nil {
			t.Fatalf("posting %s: %v", month.Label(), err)
		}
		line := lineFor(t, run, "CAP")
		deducted += line.PT.Amount
		switch i {
		case 0, 1:
			if line.PT.Amount != Rupees(200) {
				t.Errorf("%s deducted %s, want 200", month.Label(), line.PT.Amount)
			}
		case 2:
			if line.PT.Amount != Rupees(100) || !line.PT.CapApplied {
				t.Errorf("%s deducted %s (capped=%v), want 100 and the cap",
					month.Label(), line.PT.Amount, line.PT.CapApplied)
			}
		case 3:
			if line.PT.Amount != 0 {
				t.Errorf("%s deducted %s after the ceiling was reached", month.Label(), line.PT.Amount)
			}
		}
	}
	if deducted != Rupees(500) {
		t.Errorf("the year's professional tax = %s, want the ceiling of 500", deducted)
	}
}

func TestStateInsuranceContinuationAcrossPostedMonths(t *testing.T) {
	e := member("ESI", Rupees(20000), 0, 0, 0)
	e.ESICNumber = "1234567890"
	r, cfg := testRegister(t, e)

	if _, err := r.Post(cfg, NewMonth(2026, time.April), nil, NewDate(2026, time.May, 1)); err != nil {
		t.Fatalf("posting April: %v", err)
	}
	// A rise in May takes the wage over the limit, inside the same
	// contribution period.
	e.Pay.Basic = Rupees(26000)
	if _, err := r.Put(cfg, e); err != nil {
		t.Fatalf("recording the rise: %v", err)
	}
	may, err := r.Compute(cfg, NewMonth(2026, time.May), nil)
	if err != nil {
		t.Fatalf("computing May: %v", err)
	}
	mayLine := lineFor(t, may, "ESI")
	if !mayLine.ESI.Covered || !mayLine.ESI.ContinuedThroughPeriod {
		t.Fatalf("coverage did not continue after the rise: covered=%v reason=%q",
			mayLine.ESI.Covered, mayLine.ESI.Reason)
	}
	if mayLine.ESI.EmployerShare != Rupees(845) {
		t.Errorf("the employer's share on the whole 26,000 = %s, want 845", mayLine.ESI.EmployerShare)
	}

	// October begins a new contribution period and coverage stops.
	for _, month := range []Month{
		NewMonth(2026, time.May), NewMonth(2026, time.June), NewMonth(2026, time.July),
		NewMonth(2026, time.August), NewMonth(2026, time.September),
	} {
		if _, err := r.Post(cfg, month, nil, month.Last()); err != nil {
			t.Fatalf("posting %s: %v", month.Label(), err)
		}
	}
	october, err := r.Compute(cfg, NewMonth(2026, time.October), nil)
	if err != nil {
		t.Fatalf("computing October: %v", err)
	}
	if lineFor(t, october, "ESI").ESI.Covered {
		t.Error("coverage carried into the new contribution period")
	}
}

func TestUnpostRemovesTheMonthAndEverythingAfterIt(t *testing.T) {
	e := member("UP", Rupees(50000), 0, 0, 0)
	e.PAN = "ABCDE1234F"
	r, cfg := testRegister(t, e)
	months := []Month{
		NewMonth(2026, time.April), NewMonth(2026, time.May), NewMonth(2026, time.June),
	}
	for _, month := range months {
		if _, err := r.Post(cfg, month, nil, month.Last()); err != nil {
			t.Fatalf("posting %s: %v", month.Label(), err)
		}
	}
	removed, err := r.Unpost(NewMonth(2026, time.May))
	if err != nil {
		t.Fatalf("unposting May: %v", err)
	}
	if len(removed) != 2 {
		t.Errorf("unposting May removed %d months, want May and June", len(removed))
	}
	if got := r.LastPostedMonth(); got != NewMonth(2026, time.April) {
		t.Errorf("the last posted month is now %s, want April", got.Label())
	}
	if _, err := r.Unpost(NewMonth(2026, time.May)); err == nil {
		t.Error("unposting a month that is not posted was allowed")
	}
}

func TestAnEmployeeWithAPostedPayslipCannotBeRemoved(t *testing.T) {
	e := member("KEEP", Rupees(20000), 0, 0, 0)
	r, cfg := testRegister(t, e)
	if _, err := r.Post(cfg, NewMonth(2026, time.April), nil, NewDate(2026, time.May, 1)); err != nil {
		t.Fatalf("posting April: %v", err)
	}
	err := r.Remove("KEEP")
	if err == nil {
		t.Fatal("an employee with a posted payslip was removed")
	}
	if !strings.Contains(err.Error(), "date of leaving") {
		t.Errorf("the refusal did not point at the date of leaving: %v", err)
	}
}

func TestRunRejectsInputForSomebodyNotOnTheRegister(t *testing.T) {
	r, cfg := testRegister(t, member("ONE", Rupees(20000), 0, 0, 0))
	if _, err := r.Compute(cfg, NewMonth(2026, time.April), []MonthlyInput{{Code: "GHOST"}}); err == nil {
		t.Error("an input row for somebody not on the register was accepted")
	}
	if _, err := r.Compute(cfg, NewMonth(2026, time.April), []MonthlyInput{
		{Code: "ONE"}, {Code: "ONE"},
	}); err == nil {
		t.Error("two input rows for the same employee were accepted")
	}
	if _, err := r.Compute(cfg, NewMonth(2026, time.April), []MonthlyInput{
		{Code: "ONE", LOPDays: 40},
	}); err == nil {
		t.Error("forty days of loss of pay in April were accepted")
	}
}

func TestMissingScheduleProducesARunWarning(t *testing.T) {
	r, cfg := testRegister(t, member("W", Rupees(30000), 0, 0, 0))
	cfg.PT.StateKey = ""
	run, err := r.Compute(cfg, NewMonth(2026, time.April), nil)
	if err != nil {
		t.Fatalf("computing April: %v", err)
	}
	found := false
	for _, w := range run.Warnings {
		if strings.Contains(w, "professional tax schedule") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning that nothing was deducted: %v", run.Warnings)
	}
}

func TestProrate(t *testing.T) {
	if got := prorate(Rupees(30000), 15, 30); got != Rupees(15000) {
		t.Errorf("half of 30,000 = %s", got)
	}
	if got := prorate(Rupees(30000), 30, 30); got != Rupees(30000) {
		t.Errorf("a whole month of 30,000 = %s", got)
	}
	if got := prorate(Rupees(30000), 0, 30); got != 0 {
		t.Errorf("no paid days gave %s", got)
	}
	// 10,000 over 3 of 31 days is 967.74 — rounded to the paise, not truncated.
	if got := prorate(Rupees(10000), 3, 31); got != Paise(96774) {
		t.Errorf("3/31 of 10,000 = %s, want 967.74", got)
	}
}
