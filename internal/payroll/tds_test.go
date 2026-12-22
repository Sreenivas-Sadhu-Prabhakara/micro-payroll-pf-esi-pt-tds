package payroll

import (
	"strings"
	"testing"
	"time"
)

// taxOn runs the section 192 estimate for a flat salary over a whole year,
// asked in April, so the projection is twelve times the month and the result
// is the year's tax.
func taxOn(t *testing.T, cfg Config, e Employee, monthly Paise) TaxEstimate {
	t.Helper()
	out := EstimateTax(cfg, e, TaxInput{
		Month:            NewMonth(2026, time.April),
		SalaryThisMonth:  monthly,
		RecurringMonthly: monthly,
	})
	if !out.Computed {
		t.Fatalf("the tax was not computed: %s", out.Reason)
	}
	return out
}

func TestSlabTaxUnderTheOldRegime(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T1", Rupees(60000), 0, 0, 0)
	e.Declarations.Regime = "old"

	// 60,000 a month is 7,20,000 for the year; the standard deduction of
	// 50,000 leaves a total income of 6,70,000.
	got := taxOn(t, cfg, e, Rupees(60000))
	if got.GrossSalary != Rupees(720000) {
		t.Fatalf("projected salary = %s, want 7,20,000", got.GrossSalary)
	}
	if got.StandardDeduction != Rupees(50000) {
		t.Fatalf("standard deduction = %s, want 50,000", got.StandardDeduction)
	}
	if got.TotalIncome != Rupees(670000) {
		t.Fatalf("total income = %s, want 6,70,000", got.TotalIncome)
	}
	// Nil to 2,50,000, then 5% of 2,50,000 = 12,500, then 20% of 1,70,000 = 34,000.
	if got.TaxOnTotalIncome != Rupees(46500) {
		t.Errorf("tax = %s, want 46,500", got.TaxOnTotalIncome)
	}
	if got.Cess != Rupees(1860) { // 4% of 46,500
		t.Errorf("cess = %s, want 1,860", got.Cess)
	}
	if got.TotalTax != Rupees(48360) {
		t.Errorf("total tax = %s, want 48,360", got.TotalTax)
	}
	// Asked in April, the year's tax is spread over twelve months.
	if got.MonthsRemaining != 12 {
		t.Fatalf("months remaining = %d", got.MonthsRemaining)
	}
	if got.ThisMonth != Rupees(4030) { // 48,360 ÷ 12
		t.Errorf("this month = %s, want 4,030", got.ThisMonth)
	}
}

func TestRebateWipesTheTaxAtTheCeiling(t *testing.T) {
	cfg := DefaultConfig()
	// 1,06,250 a month is 12,75,000; the new regime's 75,000 standard
	// deduction leaves exactly 12,00,000, which the rebate covers in full.
	e := member("T2", Rupees(106250), 0, 0, 0)
	got := taxOn(t, cfg, e, Rupees(106250))
	if got.TotalIncome != Rupees(1200000) {
		t.Fatalf("total income = %s, want 12,00,000", got.TotalIncome)
	}
	if got.TaxOnTotalIncome != Rupees(60000) {
		t.Fatalf("tax before the rebate = %s, want 60,000", got.TaxOnTotalIncome)
	}
	if got.Rebate != Rupees(60000) || got.TaxAfterRebate != 0 {
		t.Errorf("rebate %s leaving %s, want the whole 60,000 and nothing left", got.Rebate, got.TaxAfterRebate)
	}
	if got.TotalTax != 0 || got.ThisMonth != 0 {
		t.Errorf("total %s, this month %s — nothing should be deducted", got.TotalTax, got.ThisMonth)
	}
}

func TestMarginalReliefJustAboveTheRebateCeiling(t *testing.T) {
	cfg := DefaultConfig()
	// A total income of 12,10,000 — ten thousand over the ceiling. Without
	// marginal relief the tax would jump from nothing to 61,500 plus cess for
	// ten thousand rupees of extra income.
	// The whole year's salary is paid in April, so the projection is that one
	// figure: 12,85,000 less the 75,000 standard deduction.
	e := member("T3", Rupees(1285000), 0, 0, 0)
	got := EstimateTax(cfg, e, TaxInput{
		Month:            NewMonth(2026, time.April),
		SalaryThisMonth:  Rupees(1285000),
		RecurringMonthly: 0,
	})
	if !got.Computed {
		t.Fatalf("not computed: %s", got.Reason)
	}
	if got.TotalIncome != Rupees(1210000) {
		t.Fatalf("total income = %s, want 12,10,000", got.TotalIncome)
	}
	if got.TaxOnTotalIncome != Rupees(61500) {
		t.Fatalf("tax before relief = %s, want 61,500", got.TaxOnTotalIncome)
	}
	if got.TaxAfterRebate != Rupees(10000) {
		t.Errorf("after marginal relief the tax is %s, want the 10,000 by which the income exceeds "+
			"the ceiling", got.TaxAfterRebate)
	}
	if got.TotalTax != Rupees(10400) { // 10,000 plus 4% cess
		t.Errorf("total tax = %s, want 10,400", got.TotalTax)
	}
}

func TestOldRegimeDeductionsAndNewRegimeRefusals(t *testing.T) {
	cfg := DefaultConfig()
	declarations := Declarations{
		Section80C:        Rupees(200000), // over the limit on purpose
		Section80D:        Rupees(25000),
		HousePropertyLoss: Rupees(300000), // over the set-off limit on purpose
	}

	old := member("T4", Rupees(100000), 0, 0, 0)
	old.Declarations = declarations
	old.Declarations.Regime = "old"
	gotOld := taxOn(t, cfg, old, Rupees(100000))
	if gotOld.ChapterVIA != Rupees(175000) {
		t.Errorf("Chapter VI-A = %s, want 1,75,000 — 80C limited to 1,50,000 plus 80D of 25,000",
			gotOld.ChapterVIA)
	}
	if gotOld.HousePropertySetOff != Rupees(200000) {
		t.Errorf("house property set-off = %s, want it limited to 2,00,000", gotOld.HousePropertySetOff)
	}
	// 12,00,000 less 50,000 standard, less 2,00,000 house property, less
	// 1,75,000 Chapter VI-A = 7,75,000.
	if gotOld.TotalIncome != Rupees(775000) {
		t.Fatalf("total income under the old regime = %s, want 7,75,000", gotOld.TotalIncome)
	}

	fresh := member("T5", Rupees(100000), 0, 0, 0)
	fresh.Declarations = declarations
	fresh.Declarations.Regime = "new-fy2025-26"
	gotNew := taxOn(t, cfg, fresh, Rupees(100000))
	if gotNew.ChapterVIA != 0 || gotNew.HousePropertySetOff != 0 {
		t.Errorf("the new regime allowed Chapter VI-A of %s and a set-off of %s",
			gotNew.ChapterVIA, gotNew.HousePropertySetOff)
	}
	if gotNew.TotalIncome != Rupees(1125000) {
		t.Errorf("total income under the new regime = %s, want 11,25,000", gotNew.TotalIncome)
	}
}

func TestProfessionalTaxIsDeductibleOnlyWhereTheRegimeAllowsIt(t *testing.T) {
	cfg := DefaultConfig()
	in := TaxInput{
		Month:                    NewMonth(2026, time.April),
		SalaryThisMonth:          Rupees(60000),
		RecurringMonthly:         Rupees(60000),
		ProfessionalTaxThisMonth: Rupees(200),
		ProfessionalTaxRecurring: Rupees(200),
	}
	old := member("T6", Rupees(60000), 0, 0, 0)
	old.Declarations.Regime = "old"
	gotOld := EstimateTax(cfg, old, in)
	if gotOld.ProfessionalTax != Rupees(2400) {
		t.Errorf("professional tax deduction = %s, want 2,400 for the year", gotOld.ProfessionalTax)
	}

	fresh := member("T7", Rupees(60000), 0, 0, 0)
	fresh.Declarations.Regime = "new-fy2025-26"
	gotNew := EstimateTax(cfg, fresh, in)
	if gotNew.ProfessionalTax != 0 {
		t.Errorf("the new regime deducted professional tax of %s", gotNew.ProfessionalTax)
	}
}

func TestPreviousEmployerFiguresAreTakenIn(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T8", Rupees(100000), 0, 0, 0)
	e.Declarations.Regime = "old"
	e.Declarations.PreviousEmployerSalary = Rupees(400000)
	e.Declarations.PreviousEmployerTDS = Rupees(15000)

	got := EstimateTax(cfg, e, TaxInput{
		Month:            NewMonth(2026, time.October),
		SalaryPaidSoFar:  0,
		SalaryThisMonth:  Rupees(100000),
		RecurringMonthly: Rupees(100000),
	})
	if !got.Computed {
		t.Fatalf("not computed: %s", got.Reason)
	}
	// October leaves six months including itself: 6,00,000 from this employer
	// plus 4,00,000 from the previous one.
	if got.GrossSalary != Rupees(1000000) {
		t.Fatalf("projected salary = %s, want 10,00,000", got.GrossSalary)
	}
	if got.PreviousEmployerTDS != Rupees(15000) {
		t.Errorf("previous employer's TDS = %s", got.PreviousEmployerTDS)
	}
	if got.StillToDeduct != got.TotalTax-Rupees(15000) {
		t.Errorf("still to deduct %s against a total of %s; the previous employer's deduction was "+
			"not credited", got.StillToDeduct, got.TotalTax)
	}
	if got.MonthsRemaining != 6 {
		t.Errorf("months remaining in October = %d, want 6", got.MonthsRemaining)
	}
}

func TestSurchargeWithMarginalRelief(t *testing.T) {
	cfg := DefaultConfig()
	regime := cfg.TDS.Regimes["old"]
	regime.Surcharge = []SurchargeSlab{{Above: Rupees(5000000), RateBP: 1000}}
	cfg.TDS.Regimes["old"] = regime

	e := member("T9", Rupees(421000), 0, 0, 0)
	e.Declarations.Regime = "old"
	// 50,52,000 of salary less the 50,000 standard deduction is 50,02,000 —
	// two thousand over the threshold, where a ten per cent surcharge on a tax
	// of about 14,25,000 would otherwise cost far more than the two thousand.
	got := taxOn(t, cfg, e, Rupees(421000))
	if got.TotalIncome != Rupees(5002000) {
		t.Fatalf("total income = %s, want 50,02,000", got.TotalIncome)
	}
	if got.MarginalRelief == 0 {
		t.Fatal("no marginal relief was given just above the surcharge threshold")
	}
	taxAtThreshold, _ := taxOnSlabs(regime.Slabs, Rupees(5000000))
	ceiling := taxAtThreshold + Rupees(2000)
	if got.TaxAfterRebate+got.Surcharge > ceiling {
		t.Errorf("tax plus surcharge of %s is above the relief ceiling of %s",
			got.TaxAfterRebate+got.Surcharge, ceiling)
	}

	// Well above the threshold the surcharge applies in full.
	rich := member("T10", Rupees(1000000), 0, 0, 0)
	rich.Declarations.Regime = "old"
	gotRich := taxOn(t, cfg, rich, Rupees(1000000))
	if gotRich.MarginalRelief != 0 {
		t.Errorf("relief of %s was given well above the threshold", gotRich.MarginalRelief)
	}
	if gotRich.Surcharge != BasisPoints(1000).Apply(gotRich.TaxAfterRebate) {
		t.Errorf("surcharge = %s, want ten per cent of %s", gotRich.Surcharge, gotRich.TaxAfterRebate)
	}
}

func TestNoSurchargeScheduleWarnsRatherThanGuessing(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T11", Rupees(600000), 0, 0, 0)
	e.Declarations.Regime = "old"
	got := taxOn(t, cfg, e, Rupees(600000))
	if got.Surcharge != 0 {
		t.Errorf("a surcharge of %s was applied with no schedule in the config", got.Surcharge)
	}
	if len(got.Warnings) == 0 {
		t.Fatal("an income above the surcharge threshold produced no warning")
	}
	found := false
	for _, w := range got.Warnings {
		if len(w) > 0 && containsFold(w, "surcharge") {
			found = true
		}
	}
	if !found {
		t.Errorf("the warnings do not mention the surcharge: %v", got.Warnings)
	}
}

func TestMissingPANIsWarnedAbout(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T12", Rupees(200000), 0, 0, 0)
	e.Declarations.Regime = "old"
	got := taxOn(t, cfg, e, Rupees(200000))
	found := false
	for _, w := range got.Warnings {
		if containsFold(w, "397(2)") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning about the missing permanent account number: %v", got.Warnings)
	}
}

func TestTheDeductionCatchesUpWhenPayRisesMidYear(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T13", Rupees(200000), 0, 0, 0)
	e.Declarations.Regime = "old"
	e.PAN = "ABCDE1234F"

	// Six months at 50,000 have been paid and 10,000 of tax deducted; the pay
	// has now gone to 2,00,000 for the rest of the year.
	got := EstimateTax(cfg, e, TaxInput{
		Month:            NewMonth(2026, time.October),
		SalaryPaidSoFar:  Rupees(300000),
		SalaryThisMonth:  Rupees(200000),
		RecurringMonthly: Rupees(200000),
		DeductedSoFar:    Rupees(10000),
	})
	if !got.Computed {
		t.Fatalf("not computed: %s", got.Reason)
	}
	if got.GrossSalary != Rupees(1500000) {
		t.Fatalf("projected salary = %s, want 15,00,000", got.GrossSalary)
	}
	if got.StillToDeduct != got.TotalTax-Rupees(10000) {
		t.Errorf("still to deduct = %s, want the total of %s less the 10,000 already taken",
			got.StillToDeduct, got.TotalTax)
	}
	if got.ThisMonth <= 0 {
		t.Fatal("nothing is being deducted after a rise")
	}
	// Spread over the six months that are left, not over one.
	spread := Paise(int64(got.StillToDeduct) / 6)
	if diff := got.ThisMonth - cfg.TDS.Rounding.Round(spread); diff != 0 {
		t.Errorf("this month = %s, want the remaining %s spread over six months (%s)",
			got.ThisMonth, got.StillToDeduct, cfg.TDS.Rounding.Round(spread))
	}
}

func TestTheLastMonthTakesTheWholeBalance(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T14", Rupees(100000), 0, 0, 0)
	e.Declarations.Regime = "old"
	e.PAN = "ABCDE1234F"
	got := EstimateTax(cfg, e, TaxInput{
		Month:            NewMonth(2027, time.March),
		SalaryPaidSoFar:  Rupees(1100000),
		SalaryThisMonth:  Rupees(100000),
		RecurringMonthly: Rupees(100000),
		DeductedSoFar:    Rupees(50000),
	})
	if got.MonthsRemaining != 1 {
		t.Fatalf("months remaining in March = %d", got.MonthsRemaining)
	}
	if got.ThisMonth != got.StillToDeduct {
		t.Errorf("March deducted %s of a balance of %s; the last month takes all of it",
			got.ThisMonth, got.StillToDeduct)
	}
}

func TestNothingToDeductGivesNothing(t *testing.T) {
	cfg := DefaultConfig()
	e := member("T15", Rupees(20000), 0, 0, 0)
	got := taxOn(t, cfg, e, Rupees(20000))
	if got.ThisMonth != 0 {
		t.Errorf("this month = %s on a salary under the exemption limit", got.ThisMonth)
	}
	if got.StillToDeduct != 0 {
		t.Errorf("still to deduct = %s", got.StillToDeduct)
	}
}

func TestSection288ARoundingOfTotalIncome(t *testing.T) {
	if got := roundToNearest(Rupees(670004), Rupees(10)); got != Rupees(670000) {
		t.Errorf("6,70,004 rounded = %s, want 6,70,000", got)
	}
	if got := roundToNearest(Rupees(670005), Rupees(10)); got != Rupees(670010) {
		t.Errorf("6,70,005 rounded = %s, want 6,70,010", got)
	}
	if got := roundToNearest(Paise(0), Rupees(10)); got != 0 {
		t.Errorf("nought rounded = %s", got)
	}
}

func TestTaxWithNoRegimeIsRefusedNotGuessed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TDS.DefaultRegime = ""
	e := member("T16", Rupees(100000), 0, 0, 0)
	got := EstimateTax(cfg, e, TaxInput{
		Month: NewMonth(2026, time.April), SalaryThisMonth: Rupees(100000), RecurringMonthly: Rupees(100000),
	})
	if got.Computed {
		t.Error("a tax was computed with no regime selected")
	}
	if got.ThisMonth != 0 || got.Reason == "" {
		t.Errorf("deducted %s with no regime, reason %q", got.ThisMonth, got.Reason)
	}
}

func containsFold(haystack, needle string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}
