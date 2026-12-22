package payroll

import (
	"fmt"
	"time"
)

// The dates on which the law changed, and what changed with each. A payroll
// month picks its rules from here, so a month run late is still run on the
// rules that were in force for it. The figures that go with these dates are in
// the rate file; the one figure held here is the one-half test on wages. The
// README's rules table carries the same sources.
var (
	// UniformWagesFrom is the day the Code on Social Security, 2020 came into
	// force, and with it one definition of wages, section 2(88), for the
	// provident fund and state insurance alike. The labour ministry tests it
	// month by month.
	// https://www.cyrilshroff.com/wp-content/uploads/2026/05/Client-Alert-Labour-Codes-Implementation-of-Rules.pdf
	// https://prsindia.org/files/bills_acts/bills_parliament/2020/Code%20On%20Social%20Security,%202020.pdf
	UniformWagesFrom = NewDate(2025, time.November, 21)

	// NewTaxActFrom is the first day of the Income-tax Act, 2025 and of the
	// Income-tax Rules, 2026 with their renumbered forms.
	// https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance
	NewTaxActFrom = NewDate(2026, time.April, 1)

	// NewEPFSchemesFrom is the day the provident fund, pension and insurance
	// schemes of 2026 replaced those of 1952, 1995 and 1976.
	// https://assets.kpmg.com/content/dam/kpmgsites/in/pdf/2026/07/KPMG-Flash-News-New-Social-Security-Schemes-2026.pdf
	NewEPFSchemesFrom = NewDate(2026, time.June, 29)

	// NewEPFCeilingFrom is the day the wage ceiling went from 15,000 to 25,000
	// rupees: S.O. 5109(E), 17 September 2026.
	// https://www.staffnews.in/wp-content/uploads/2026/10/EPFO_Wage_Ceiling_FAQs.pdf
	NewEPFCeilingFrom = NewDate(2026, time.September, 17)
)

// The shipped ceilings, before and from NewEPFCeilingFrom, for the provident
// fund, the pension scheme and the insurance scheme alike. The 15,000 notified
// on 15 October 2026 limits only the Central Government's own 1.16 per cent.
var (
	oldEPFCeiling = Rupees(15000)
	newEPFCeiling = Rupees(25000)
)

// noMemberAdminCharge is the month's charge for an establishment with a
// provident fund code and no contributing member: EPFO FAQ, question 13.
var noMemberAdminCharge = Rupees(75)

func shippedCeilings() EPFCeilings {
	return EPFCeilings{
		From:               NewEPFCeilingFrom,
		WageCeiling:        newEPFCeiling,
		PensionWageCeiling: newEPFCeiling,
		EDLIWageCeiling:    newEPFCeiling,
		Source:             "S.O. 5109(E), 17 September 2026; EPFO FAQs on the revision of the wage ceiling",
	}
}

// uniformWages reports whether a month is run on the one definition of wages.
// The definition began inside November 2025; that month stays on the old rules
// as a whole, and the run says so.
func uniformWages(m Month) bool { return !m.First().Before(UniformWagesFrom) }

// newEPFSchemes reports whether a month's contributions fall under the schemes
// of 2026: a month's contribution falls due after the month ends.
func newEPFSchemes(m Month) bool { return !m.Last().Before(NewEPFSchemesFrom) }

// halfTest applies the first proviso to section 2(88): what is left out of
// wages may not be more than half of all the pay, and the part above half is
// added back. counted is basic, dearness and retaining allowance and anything
// else that is not on the list of excluded items.
func halfTest(counted, gross Paise) (wages, addedBack Paise) {
	addedBack = Max(gross-counted-gross/2, 0)
	return counted + addedBack, addedBack
}

// StatutoryWages is an ordinary full month's wages for the provident fund and,
// from December 2025, for state insurance.
func (p Pay) StatutoryWages(m Month) Paise {
	counted := p.Basic + p.DearnessAllowance + p.RetainingAllowance
	if !uniformWages(m) {
		return counted
	}
	wages, _ := halfTest(counted+p.allowancesAsWages(), p.Gross())
	return wages
}

func pensionSchemeName(m Month) string {
	if newEPFSchemes(m) {
		return "Employees' Pension Scheme, 2026"
	}
	return "Employees' Pension Scheme, 1995"
}

func insuranceSchemeName(m Month) string {
	if newEPFSchemes(m) {
		return "Employees' Deposit Linked Insurance Scheme, 2026"
	}
	return "Employees' Deposit Linked Insurance Scheme, 1976"
}

// esiRule names the state insurance law for a month. The old rule number is
// given for the months it governed; no paragraph is quoted for the new one.
func esiRule(m Month, oldRule string) string {
	if uniformWages(m) {
		return "Code on Social Security, 2020, and the rules and regulations under it"
	}
	return "Employees' State Insurance (Central) Rules, 1950, " + oldRule
}

// TaxLaw is the names and numbers that go on salary tax for a month: the same
// rules, under the 1961 Act up to March 2026 and the 2025 Act from April 2026.
// Section numbers are from the Act as gazetted on 21 August 2025,
// https://egazette.gov.in/WriteReadData/2025/265620.pdf ; the forms from
// https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf
type TaxLaw struct {
	Act               string `json:"act"`
	YearName          string `json:"yearName"`
	SalaryTDS         string `json:"salaryTDS"`
	StandardDeduction string `json:"standardDeduction"`
	ProfessionalTax   string `json:"professionalTax"`
	PreviousEmployer  string `json:"previousEmployer"`
	HouseLoss         string `json:"houseLoss"`
	HouseLossLimit    string `json:"houseLossLimit"`
	Rebate            string `json:"rebate"`
	Savings           string `json:"savings"`
	OwnPension        string `json:"ownPension"`
	EmployerPension   string `json:"employerPension"`
	HealthInsurance   string `json:"healthInsurance"`
	DeductionsChapter string `json:"deductionsChapter"`
	NoPAN             string `json:"noPAN"`
	TAN               string `json:"tan"`
	Return            string `json:"return"`
	Certificate       string `json:"certificate"`
}

// TaxLawFor picks the Act by the payroll month, which is also what decides the
// tax year.
func TaxLawFor(m Month) TaxLaw {
	if m.First().Before(NewTaxActFrom) {
		return TaxLaw{
			Act: "Income-tax Act, 1961", YearName: "financial year",
			SalaryTDS: "192", StandardDeduction: "16(ia)", ProfessionalTax: "16(iii)",
			PreviousEmployer: "192(2)", HouseLoss: "192(2B)", HouseLossLimit: "71(3A)", Rebate: "87A",
			Savings: "80C", OwnPension: "80CCD(1B)", EmployerPension: "80CCD(2)", HealthInsurance: "80D",
			DeductionsChapter: "Chapter VI-A", NoPAN: "206AA", TAN: "203A",
			Return:      "Form 24Q under rule 31A of the Income-tax Rules, 1962",
			Certificate: "Form 16",
		}
	}
	return TaxLaw{
		Act: "Income-tax Act, 2025", YearName: "tax year",
		SalaryTDS: "392", StandardDeduction: "19(1), Table, Sl. No. 2", ProfessionalTax: "19(1), Table, Sl. No. 1",
		PreviousEmployer: "392(4)", HouseLoss: "392(4)", HouseLossLimit: "109(1)(b)", Rebate: "156",
		Savings: "123", OwnPension: "124(3)", EmployerPension: "124(1)", HealthInsurance: "126",
		DeductionsChapter: "Chapter VIII", NoPAN: "397(2)", TAN: "397(1)",
		Return:      "Form 138 under the Income-tax Rules, 2026",
		Certificate: "Form 130",
	}
}

// rebateSection shows the shipped rebate under the number it has in the month;
// a section the employer typed is left as typed.
func (l TaxLaw) rebateSection(saved string) string {
	if saved == "87A" {
		return l.Rebate
	}
	return saved
}

func (l TaxLaw) missingPAN() string {
	rate := "a higher rate"
	if l.NoPAN == "397(2)" {
		rate = "20 per cent, or the ordinary rate if that is higher,"
	}
	return fmt.Sprintf("Section %s of the %s requires %s where the employee has not given one, and "+
		"this tool has not applied any higher rate.", l.NoPAN, l.Act, rate)
}

// ---------- a rate file saved before the law changed ----------

// OutdatedRate is something in the saved rate file that the law has since
// changed: what it is, what the file says, what it should say and since when.
type OutdatedRate struct {
	What   string `json:"what"`
	Saved  string `json:"saved"`
	Now    string `json:"now"`
	Since  Date   `json:"since"`
	Source string `json:"source"`
}

func (e EPFConfig) ceilingsOutdated() bool {
	want := func(d Date, amount Paise) bool {
		at := e.CeilingsOn(d)
		return at.WageCeiling == amount && at.PensionWageCeiling == amount && at.EDLIWageCeiling == amount
	}
	lastOld := NewDate(NewEPFCeilingFrom.Year, NewEPFCeilingFrom.Month, NewEPFCeilingFrom.Day-1)
	return !want(lastOld, oldEPFCeiling) || !want(NewEPFCeilingFrom, newEPFCeiling)
}

// Outdated lists what a saved rate file still has wrong. Nothing is changed
// until the employer takes the new figures with TakeCurrentRates.
func (c Config) Outdated() []OutdatedRate {
	out := []OutdatedRate{}
	if c.EPF.ceilingsOutdated() {
		at := c.EPF.CeilingsOn(NewEPFCeilingFrom)
		out = append(out, OutdatedRate{
			What: "Wage ceiling for the provident fund, the pension scheme and the insurance scheme",
			Saved: fmt.Sprintf("₹%s, ₹%s and ₹%s on %s", at.WageCeiling, at.PensionWageCeiling,
				at.EDLIWageCeiling, NewEPFCeilingFrom),
			Now: fmt.Sprintf("₹%s for all three from %s, and ₹%s for all three before it",
				newEPFCeiling, NewEPFCeilingFrom, oldEPFCeiling),
			Since:  NewEPFCeilingFrom,
			Source: shippedCeilings().Source,
		})
	}
	if c.EPF.AdminChargesNoMembers == nil {
		out = append(out, OutdatedRate{
			What:   "Provident fund administrative charge for a month with no contributing member",
			Saved:  "not in the file, so nothing is charged",
			Now:    fmt.Sprintf("₹%s for the month", noMemberAdminCharge),
			Since:  NewEPFCeilingFrom,
			Source: "EPFO FAQs on the revision of the wage ceiling, question 13 (October 2026); the charge itself may be older",
		})
	}
	if renamed := c; renamed.renameLaws() {
		out = append(out, OutdatedRate{
			What:   "The names of the laws shown beside the rates",
			Saved:  "the provident fund and state insurance Acts of 1952 and 1948, and the Income-tax Act, 1961",
			Now:    "the Code on Social Security, 2020 and the Income-tax Act, 2025, with the old names for earlier months",
			Since:  UniformWagesFrom,
			Source: "the Code came into force on 21 November 2025 and the Income-tax Act, 2025 on 1 April 2026",
		})
	}
	return out
}

// TakeCurrentRates returns the config with everything Outdated lists put
// right, and every other figure as the employer left it.
func (c Config) TakeCurrentRates() Config {
	if c.EPF.ceilingsOutdated() {
		kept := []EPFCeilings{shippedCeilings()}
		for _, later := range c.EPF.CeilingsFrom {
			if later.From.After(NewEPFCeilingFrom) {
				kept = append(kept, later)
			}
		}
		c.EPF.CeilingsFrom = kept
		c.EPF.WageCeiling, c.EPF.PensionWageCeiling, c.EPF.EDLIWageCeiling =
			oldEPFCeiling, oldEPFCeiling, oldEPFCeiling
	}
	if c.EPF.AdminChargesNoMembers == nil {
		charge := noMemberAdminCharge
		c.EPF.AdminChargesNoMembers = &charge
	}
	c.renameLaws()
	return c
}

// renameLaws swaps the law names shipped before the change for the current
// ones, and reports whether there were any. Text the employer has edited is
// not touched. The regimes are copied, so the caller's map is left alone.
func (c *Config) renameLaws() bool {
	shipped := DefaultConfig()
	changed := false
	swap := func(text *string, old, now string) {
		if *text == old {
			*text, changed = now, true
		}
	}
	swap(&c.EPF.Source, oldEPFSource, shipped.EPF.Source)
	swap(&c.ESI.Source, oldESISource, shipped.ESI.Source)
	swap(&c.TDS.Source, oldTDSSource, shipped.TDS.Source)
	regimes := make(map[string]Regime, len(c.TDS.Regimes))
	for key, regime := range c.TDS.Regimes {
		if now, ok := shipped.TDS.Regimes[key]; ok {
			swap(&regime.Label, oldNewRegimeLabel, now.Label)
			swap(&regime.Source, oldNewRegimeSource, now.Source)
			swap(&regime.Note, oldNewRegimeNote, now.Note)
			swap(&regime.Source, oldOldRegimeSource, now.Source)
		}
		regimes[key] = regime
	}
	c.TDS.Regimes = regimes
	return changed
}

// The texts shipped in the rate file before the change, to recognise them in a
// saved one.
const (
	oldEPFSource = "Employees' Provident Funds and Miscellaneous Provisions Act, 1952; " +
		"Employees' Provident Funds Scheme, 1952; Employees' Pension Scheme, 1995; " +
		"Employees' Deposit Linked Insurance Scheme, 1976"
	oldESISource = "Employees' State Insurance Act, 1948; Employees' State Insurance " +
		"(Central) Rules, 1950 — rule 50 (wage limit), rule 51 (rates), " +
		"rule 52 (exemption from the employee's own share)"
	oldTDSSource = "Income-tax Act, 1961, section 192 (deduction at the average rate on the " +
		"estimated salary income for the financial year); the rates in force come from " +
		"the First Schedule to the annual Finance Act"
	oldNewRegimeLabel  = "New regime, section 115BAC — schedule written for FY 2025-26"
	oldNewRegimeSource = "Income-tax Act, 1961, section 115BAC(1A); rates as enacted by the " +
		"Finance Act, 2025 for the financial year 2025-26. Standard deduction " +
		"under section 16(ia). Rebate under section 87A."
	oldNewRegimeNote = "The key carries the financial year on purpose. These are the figures " +
		"for FY 2025-26 and they are not the figures for any other year. Copy the " +
		"entry, rename it for your year and put in that year's Finance Act " +
		"schedule before running a payroll for a later year."
	oldOldRegimeSource = "Part III of the First Schedule to the annual Finance Act " +
		"(the rates in force for the financial year). Standard deduction under " +
		"section 16(ia); professional tax under section 16(iii); Chapter VI-A " +
		"deductions; set-off of a loss from house property under section 71."
)

// ---------- months already posted ----------

// OutdatedPost is a posted month whose figures the law change shows to be
// wrong, and whose payslips they are. The month stays as it was posted.
type OutdatedPost struct {
	Month Month    `json:"month"`
	Codes []string `json:"codes"`
}

// OutdatedPosts finds posted months worked out on the old wage definition or
// the old ceiling after they had been replaced, and staff left out of the fund
// after the new ceiling took them in. It judges by the figures in the payslip,
// so a special allowance nobody has marked cannot be seen here.
func (r *Register) OutdatedPosts(cfg Config) []OutdatedPost {
	out := []OutdatedPost{}
	for _, run := range r.Runs {
		codes := []string{}
		for _, line := range run.Result.Lines {
			// Somebody since taken off the register is judged by the payslip alone.
			employee, _ := r.Find(line.Code)
			if line.onOldRules(cfg, employee) ||
				(cfg.EPF.Enabled && run.Result.Establishment.PFCode != "" && line.leftOutOfFund(employee)) {
				codes = append(codes, line.Code)
			}
		}
		if len(codes) > 0 {
			out = append(out, OutdatedPost{Month: run.Month, Codes: codes})
		}
	}
	return out
}

// fullMonth takes a part month's wages back to a whole month's, which is what the
// limits are held against.
func (p Payslip) fullMonth(wages Paise) Paise {
	if p.PaidDays <= 0 {
		return wages
	}
	return wages * Paise(p.MonthDays) / Paise(p.PaidDays)
}

// underNewCeiling reports whether the month has days on the new ceiling in it for
// this employee: somebody who left before it began was rightly on the old one.
func (p Payslip) underNewCeiling(e Employee) bool {
	return !p.Month.Last().Before(NewEPFCeilingFrom) && (e.LeftOn.Zero() || !e.LeftOn.Before(NewEPFCeilingFrom))
}

func (p Payslip) leftOutOfFund(e Employee) bool {
	wages, _ := halfTest(p.PFWagesEarned, p.GrossEarned)
	wages = p.fullMonth(wages)
	return !p.EPF.Applicable && p.underNewCeiling(e) && wages > oldEPFCeiling && wages <= newEPFCeiling
}

func (p Payslip) onOldRules(cfg Config, e Employee) bool {
	wages := p.PFWagesEarned
	if uniformWages(p.Month) {
		wages, _ = halfTest(p.PFWagesEarned, p.GrossEarned)
		ceiling := cfg.ESI.ceilingFor(e)
		if p.ESI.Covered && p.ESI.Wages != wages {
			return true
		}
		// WageNotes is only on payslips worked out on the new definition, which
		// have had their insurance cover decided on it already.
		if !p.ESI.Covered && p.WageNotes == nil && !e.ExcludeFromESI && p.ESI.Wages > ceiling &&
			p.fullMonth(wages) <= ceiling && cfg.ESI.Enabled {
			return true
		}
		if p.EPF.Applicable && wages > p.PFWagesEarned && p.EPF.PFWages == p.PFWagesEarned {
			return true
		}
	}
	// Only the old ceiling can hold a whole month's fund wage at exactly 15,000
	// once wages are above it and the new ceiling has begun.
	return p.EPF.Applicable && p.underNewCeiling(e) && wages > oldEPFCeiling &&
		(p.EPF.PFWages == oldEPFCeiling || p.EPF.EPSWages == oldEPFCeiling || p.EPF.EDLIWages == oldEPFCeiling)
}
