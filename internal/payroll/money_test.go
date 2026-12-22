package payroll

import (
	"testing"
	"time"
)

func TestParsePaise(t *testing.T) {
	cases := []struct {
		in   string
		want Paise
		bad  bool
	}{
		{in: "", want: 0},
		{in: "15000", want: Rupees(15000)},
		{in: "15,000", want: Rupees(15000)},
		{in: "₹15,000.50", want: Paise(1500050)},
		{in: "Rs. 1,25,000", want: Rupees(125000)},
		{in: "0.75", want: Paise(75)},
		{in: "0.5", want: Paise(50)},
		{in: "100.", want: Rupees(100)},
		{in: "-250", want: Rupees(-250)},
		{in: "12.345", bad: true},
		{in: "twelve", bad: true},
		{in: "1.2.3", bad: true},
	}
	for _, c := range cases {
		got, err := ParsePaise(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("ParsePaise(%q) = %s, wanted an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParsePaise(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePaise(%q) = %d paise, want %d", c.in, got, c.want)
		}
	}
}

func TestPaiseString(t *testing.T) {
	cases := []struct {
		in   Paise
		want string
	}{
		{Paise(0), "0.00"},
		{Paise(75), "0.75"},
		{Rupees(999), "999.00"},
		{Rupees(1000), "1,000.00"},
		{Rupees(125000), "1,25,000.00"},
		{Paise(1249950), "12,499.50"},
		{Rupees(-1500), "-1,500.00"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.want {
			t.Errorf("Paise(%d).String() = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPaisePlainHasNoGrouping(t *testing.T) {
	if got := Rupees(125000).Plain(); got != "125000.00" {
		t.Errorf("Plain() = %q, want %q — a CSV cell must not be grouped", got, "125000.00")
	}
}

func TestAContributionIsRoundedOnce(t *testing.T) {
	for _, c := range []struct {
		mode   Rounding
		rate   BasisPoints
		wages  Paise
		rupees int64
	}{
		{RoundUp, 75, Rupees(6667), 51},       // 50.0025
		{RoundUp, 75, Rupees(20000), 150},     // exactly 150
		{RoundNearest, 50, Rupees(19499), 97}, // 97.495, which is 97.50 to the paisa
		{RoundNearest, 1200, Rupees(1125), 135},
		{RoundDown, 833, Rupees(15000), 1249}, // 1,249.50
	} {
		if got := c.mode.Share(c.rate, c.wages); got != Rupees(c.rupees) {
			t.Errorf("%s of %s per cent of %s = %s, want %d", c.mode, c.rate.Percent(), c.wages, got, c.rupees)
		}
	}
	if got := RoundNone.Share(833, Rupees(15000)); got != 124950 {
		t.Errorf("not rounded: %s, want 1,249.50", got)
	}
}

func TestBasisPointsApplyRoundsHalfAwayFromZero(t *testing.T) {
	// 8.33 per cent of fifteen thousand is 1,249.50 exactly — the half-paise
	// case that decides whether a pension share reads 1,249 or 1,250.
	if got := BasisPoints(833).Apply(Rupees(15000)); got != Paise(124950) {
		t.Fatalf("8.33%% of 15,000 = %s, want 1,249.50", got)
	}
	if got := BasisPoints(1200).Apply(Rupees(15000)); got != Rupees(1800) {
		t.Errorf("12%% of 15,000 = %s, want 1,800.00", got)
	}
	if got := BasisPoints(75).Apply(Rupees(20000)); got != Rupees(150) {
		t.Errorf("0.75%% of 20,000 = %s, want 150.00", got)
	}
	if got := BasisPoints(325).Apply(Rupees(5000)); got != Paise(16250) {
		t.Errorf("3.25%% of 5,000 = %s, want 162.50", got)
	}
	if got := BasisPoints(0).Apply(Rupees(5000)); got != 0 {
		t.Errorf("0%% of 5,000 = %s, want nought", got)
	}
}

func TestBasisPointsPercent(t *testing.T) {
	cases := map[BasisPoints]string{1200: "12", 75: "0.75", 325: "3.25", 50: "0.5", 833: "8.33", 0: "0"}
	for in, want := range cases {
		if got := in.Percent(); got != want {
			t.Errorf("BasisPoints(%d).Percent() = %q, want %q", in, got, want)
		}
	}
}

func TestRounding(t *testing.T) {
	amount := Paise(124950) // 1,249.50
	cases := map[Rounding]Paise{
		RoundNearest: Rupees(1250),
		RoundUp:      Rupees(1250),
		RoundDown:    Rupees(1249),
		RoundNone:    amount,
	}
	for mode, want := range cases {
		if got := mode.Round(amount); got != want {
			t.Errorf("%s.Round(1,249.50) = %s, want %s", mode, got, want)
		}
	}
	// Just under the half, which separates nearest from up.
	if got := RoundNearest.Round(Paise(16249)); got != Rupees(162) {
		t.Errorf("nearest of 162.49 = %s, want 162.00", got)
	}
	if got := RoundUp.Round(Paise(16201)); got != Rupees(163) {
		t.Errorf("up of 162.01 = %s, want 163.00", got)
	}
	if got := RoundUp.Round(Rupees(162)); got != Rupees(162) {
		t.Errorf("up of a whole rupee moved it to %s", got)
	}
	if err := Rounding("sideways").Validate(); err == nil {
		t.Error("an unknown rounding mode was accepted")
	}
}

func TestClampTreatsZeroCeilingAsNoCeiling(t *testing.T) {
	if got := Clamp(Rupees(50000), 0); got != Rupees(50000) {
		t.Errorf("a ceiling of nought capped the wage to %s", got)
	}
	if got := Clamp(Rupees(50000), Rupees(15000)); got != Rupees(15000) {
		t.Errorf("Clamp = %s, want 15,000", got)
	}
}

func TestFinancialYearAndPeriods(t *testing.T) {
	april := NewMonth(2026, time.April)
	march := NewMonth(2027, time.March)
	if FYOf(april) != (FinancialYear{2026}) || FYOf(march) != (FinancialYear{2026}) {
		t.Fatal("April 2026 and March 2027 should be in the same financial year")
	}
	if got := FYOf(april).Label(); got != "2026-27" {
		t.Errorf("FY label = %q, want 2026-27", got)
	}
	if got := FYOf(april).AssessmentYearLabel(); got != "" {
		t.Errorf("AY label = %q; the 2025 Act has only the tax year", got)
	}
	if got := FYOf(NewMonth(2026, time.March)).AssessmentYearLabel(); got != "2026-27" {
		t.Errorf("AY label = %q, want 2026-27", got)
	}
	if got := FYOf(april).MonthsRemaining(april); got != 12 {
		t.Errorf("months remaining in April = %d, want 12", got)
	}
	if got := FYOf(march).MonthsRemaining(march); got != 1 {
		t.Errorf("months remaining in March = %d, want 1", got)
	}
	if got := FYOf(NewMonth(2026, time.March)); got != (FinancialYear{2025}) {
		t.Errorf("March 2026 landed in FY %s", got.Label())
	}

	if got := ESIPeriodOf(NewMonth(2026, time.September)).Start; got != time.April {
		t.Errorf("September is in the %s period, want April", got)
	}
	if got := ESIPeriodOf(NewMonth(2027, time.February)); got.Start != time.October || got.StartYear != 2026 {
		t.Errorf("February 2027 is in the period starting %s %d", got.Start, got.StartYear)
	}
	if !ESIPeriodOf(NewMonth(2026, time.October)).Contains(NewMonth(2027, time.March)) {
		t.Error("October 2026 and March 2027 should be in one contribution period")
	}

	if got := QuarterOf(NewMonth(2026, time.July)).Number; got != 2 {
		t.Errorf("July is in quarter %d, want 2", got)
	}
	if got := QuarterOf(NewMonth(2027, time.January)).Number; got != 4 {
		t.Errorf("January is in quarter %d, want 4", got)
	}
}

func TestDateValidationRejectsADayThatDoesNotExist(t *testing.T) {
	if err := NewDate(2026, time.February, 30).Validate(); err == nil {
		t.Error("30 February 2026 was accepted")
	}
	if err := NewDate(2024, time.February, 29).Validate(); err != nil {
		t.Errorf("29 February 2024 was rejected: %v", err)
	}
	if _, err := ParseDate("2026-13-01"); err == nil {
		t.Error("month 13 was accepted")
	}
	if got, err := ParseDate("2026-04-01"); err != nil || got.String() != "2026-04-01" {
		t.Errorf("ParseDate round trip gave %q, %v", got, err)
	}
}

func TestMonthAdd(t *testing.T) {
	if got := NewMonth(2026, time.December).Add(1); got != NewMonth(2027, time.January) {
		t.Errorf("December + 1 = %s", got)
	}
	if got := NewMonth(2026, time.January).Add(-1); got != NewMonth(2025, time.December) {
		t.Errorf("January - 1 = %s", got)
	}
	if got := NewMonth(2026, time.February).Days(); got != 28 {
		t.Errorf("February 2026 has %d days", got)
	}
}
