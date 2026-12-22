package payroll

import (
	"fmt"
	"strings"
)

// Field caps. These exist so a pasted document cannot bloat the data file and
// a mistyped amount cannot produce a payslip nobody notices is absurd.
const (
	// MaxTextLen caps every free-text field.
	MaxTextLen = 200
	// MaxEmployees caps the register. This is a tool for a shop, not a
	// payroll bureau; the cap stops a broken import filling the disk.
	MaxEmployees = 500
	// MaxMonthlyAmount caps any single monthly figure at one crore rupees,
	// which is far beyond anything this tool is for and catches a salary typed
	// in paise.
	MaxMonthlyAmount = Paise(1000000000)
	// MaxAnnualAmount caps a yearly figure at ten crore.
	MaxAnnualAmount = Paise(10000000000)
)

// Pay is the monthly pay structure, in the components the statutes care about.
//
// The split is not cosmetic. Provident fund and state insurance are computed on
// wages as section 2(88) of the Code on Social Security, 2020 defines them:
// all pay, less a list of excluded items such as house rent allowance,
// conveyance and overtime, with whatever part of those is above half of all the
// pay added back. For months to November 2025 the fund went on basic, dearness
// and retaining allowance and insurance on the whole pay. Neither can be worked
// out unless the components are held separately.
type Pay struct {
	Basic              Paise `json:"basic"`
	DearnessAllowance  Paise `json:"dearnessAllowance"`
	RetainingAllowance Paise `json:"retainingAllowance"`
	HouseRentAllowance Paise `json:"houseRentAllowance"`
	OtherAllowances    Paise `json:"otherAllowances"`

	// OtherAllowancesAsWages is how much of the other allowances counts as
	// wages because it is on no list of excluded items: a special allowance
	// does, a conveyance allowance does not. Missing means nobody has said, and
	// the run asks; nought means none of it.
	OtherAllowancesAsWages *Paise `json:"otherAllowancesAsWages,omitempty"`
}

func (p Pay) allowancesAsWages() Paise {
	if p.OtherAllowancesAsWages == nil {
		return 0
	}
	return *p.OtherAllowancesAsWages
}

// Gross is the whole monthly pay.
func (p Pay) Gross() Paise {
	return p.Basic + p.DearnessAllowance + p.RetainingAllowance + p.HouseRentAllowance + p.OtherAllowances
}

func (p Pay) validate() error {
	for label, amount := range map[string]Paise{
		"basic":                amount(p.Basic),
		"dearness allowance":   amount(p.DearnessAllowance),
		"retaining allowance":  amount(p.RetainingAllowance),
		"house rent allowance": amount(p.HouseRentAllowance),
		"other allowances":     amount(p.OtherAllowances),
	} {
		if err := nonNegative(label, amount); err != nil {
			return err
		}
		if amount > MaxMonthlyAmount {
			return fmt.Errorf("%s is %s a month, which is beyond what this tool is for; "+
				"amounts are in rupees, not paise", label, amount)
		}
	}
	if err := nonNegative("the part of the other allowances that counts as wages", p.allowancesAsWages()); err != nil {
		return err
	}
	if p.allowancesAsWages() > p.OtherAllowances {
		return fmt.Errorf("%s of the other allowances is marked as wages, but they come to %s",
			p.allowancesAsWages(), p.OtherAllowances)
	}
	if p.Gross() == 0 {
		return fmt.Errorf("the monthly pay is nought; at least one component is needed")
	}
	return nil
}

// amount is the identity function, present only so the validation map above
// reads as a table of labels against values.
func amount(p Paise) Paise { return p }

// Declarations are what the employee has told the employer about their income
// and their savings, which the employer takes into account when estimating the
// year's tax.
//
// From April 2026 section 392(4) and (5) of the Income-tax Act, 2025 are the
// route: Form 122 (rule 204) for salary from another employer, other income and
// a loss from house property, and Form 124 (rule 205) for claims such as
// savings. Before that it was section 192(2) and (2B) of the 1961 Act and
// Forms 12B and 12BB.
// Nothing here is verified by this tool or by the employer — it is a
// declaration, and the payslip says so.
type Declarations struct {
	Regime string `json:"regime"`

	Section80C      Paise `json:"section80C"`
	Section80CCD1B  Paise `json:"section80CCD1B"`
	Section80D      Paise `json:"section80D"`
	OtherChapterVIA Paise `json:"otherChapterVIA"`

	// HousePropertyLoss is a declared loss from house property — in practice
	// the interest on a housing loan — to be set off against salary. The
	// set-off against other heads is limited; the limit is in the rate file.
	HousePropertyLoss Paise `json:"housePropertyLoss"`

	// OtherIncome is income under another head the employee has declared so
	// that tax on it is deducted from salary. It cannot reduce the tax below the tax on the salary alone.
	OtherIncome Paise `json:"otherIncome"`

	// PreviousEmployerSalary and PreviousEmployerTDS come from the statement
	// an employee who changed jobs during the year furnishes. Without them the new employer applies the slabs a second time
	// from the bottom and under-deducts.
	PreviousEmployerSalary Paise `json:"previousEmployerSalary"`
	PreviousEmployerTDS    Paise `json:"previousEmployerTDS"`

	// EmployerNPSMonthly is the employer's own contribution to a pension
	// scheme, deductible under section 124 (80CCD(2) of the 1961 Act) in both
	// regimes where the regime allows it.
	EmployerNPSMonthly Paise `json:"employerNPSMonthly"`
}

func (d Declarations) validate(limits DeductionLimits) error {
	for label, value := range map[string]Paise{
		"the 80C declaration":            d.Section80C,
		"the 80CCD(1B) declaration":      d.Section80CCD1B,
		"the 80D declaration":            d.Section80D,
		"the other Chapter VI-A total":   d.OtherChapterVIA,
		"the house property loss":        d.HousePropertyLoss,
		"the other income":               d.OtherIncome,
		"the previous employer's salary": d.PreviousEmployerSalary,
		"the previous employer's TDS":    d.PreviousEmployerTDS,
	} {
		if err := nonNegative(label, value); err != nil {
			return err
		}
		if value > MaxAnnualAmount {
			return fmt.Errorf("%s is %s, which is beyond what this tool is for", label, value)
		}
	}
	if err := nonNegative("the employer's pension contribution", d.EmployerNPSMonthly); err != nil {
		return err
	}
	if d.EmployerNPSMonthly > MaxMonthlyAmount {
		return fmt.Errorf("the employer's pension contribution is %s a month, which is beyond "+
			"what this tool is for", d.EmployerNPSMonthly)
	}
	_ = limits // limits are applied when the tax is computed, not when the declaration is stored
	return nil
}

// Employee is one person on the payroll.
type Employee struct {
	Code string `json:"code"`
	Name string `json:"name"`

	// PAN is the permanent account number. The law requires tax to be deducted at a higher rate where the deductee has not furnished one; this
	// tool does not apply that higher rate, it warns that the number is
	// missing. Set HigherRateNoPAN to apply a rate the employer has been told
	// to apply.
	PAN string `json:"pan"`
	// UAN is the universal account number, which the ECR file is keyed on.
	UAN string `json:"uan"`
	// ESICNumber is the insurance number allotted to the employee.
	ESICNumber string `json:"esicNumber"`

	JoinedOn Date `json:"joinedOn"`
	LeftOn   Date `json:"leftOn"`

	Pay Pay `json:"pay"`

	// EPFMember and EPSMember are separate because they come apart in two
	// common cases: an employee above the wage ceiling who joined after it was
	// notified may be an excluded employee for the scheme altogether, and a
	// member who has passed the pension scheme's age limit stays in the
	// provident fund with the whole employer share going to the fund.
	EPFMember bool `json:"epfMember"`
	EPSMember bool `json:"epsMember"`

	// EPFFrom and EPSFrom are the days membership began, for somebody taken in
	// while already on the payroll, as staff on 15,001 to 25,000 rupees were on
	// 17 September 2026. Blank means for as long as they have been employed.
	EPFFrom Date `json:"epfFrom"`
	EPSFrom Date `json:"epsFrom"`

	// ContributeOnFullWage pays provident fund on the whole wage rather than
	// on the capped wage, which an employer and employee may agree to.
	ContributeOnFullWage bool `json:"contributeOnFullWage"`

	// VoluntaryPFRateBP is additional voluntary provident fund, taken from the
	// employee only. The employer's share does not rise with it.
	VoluntaryPFRateBP BasisPoints `json:"voluntaryPFRateBP"`

	// HasDisability selects the higher state insurance wage ceiling where one
	// applies. ExcludeFromESI is for an employee the employer has been told is
	// not coverable — a different thing from one whose wage is above the
	// ceiling, which the tool works out for itself.
	HasDisability  bool `json:"hasDisability"`
	ExcludeFromESI bool `json:"excludeFromESI"`

	// PTScheduleKey overrides the register's professional tax schedule for an
	// employee who works in another state. Empty means the register's.
	PTScheduleKey string `json:"ptScheduleKey"`
	// ExcludeFromPT is for an employee a state's Act exempts.
	ExcludeFromPT bool `json:"excludeFromPT"`

	Declarations Declarations `json:"declarations"`

	Note string `json:"note"`
}

// Normalise trims the text fields and puts the identifiers in the case the
// forms they go into use.
func (e *Employee) Normalise() {
	e.Code = strings.ToUpper(strings.TrimSpace(e.Code))
	e.Name = strings.TrimSpace(e.Name)
	e.PAN = strings.ToUpper(strings.TrimSpace(e.PAN))
	e.UAN = strings.TrimSpace(e.UAN)
	e.ESICNumber = strings.TrimSpace(e.ESICNumber)
	e.PTScheduleKey = strings.TrimSpace(e.PTScheduleKey)
	e.Declarations.Regime = strings.TrimSpace(e.Declarations.Regime)
	e.Note = strings.TrimSpace(e.Note)
}

// Validate checks everything that can be checked without the config, plus the
// things that need it.
func (e Employee) Validate(cfg Config) error {
	if e.Code == "" {
		return fmt.Errorf("an employee needs a code — a payroll number, or initials, anything short and unique")
	}
	if len(e.Code) > 32 {
		return fmt.Errorf("the code %q is longer than 32 characters", e.Code)
	}
	if strings.ContainsAny(e.Code, " \t\n,;\"") {
		return fmt.Errorf("the code %q has a space or a punctuation mark in it; it goes into CSV and "+
			"ECR files, so keep it to letters, digits, hyphens and underscores", e.Code)
	}
	if e.Name == "" {
		return fmt.Errorf("employee %s needs a name", e.Code)
	}
	for label, text := range map[string]string{"the name": e.Name, "the note": e.Note} {
		if len(text) > MaxTextLen {
			return fmt.Errorf("%s is longer than %d characters", label, MaxTextLen)
		}
	}
	if err := validatePAN(e.PAN); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if err := validateDigits("the universal account number", e.UAN, 12, 12); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if err := validateDigits("the insurance number", e.ESICNumber, 10, 17); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if err := e.JoinedOn.Validate(); err != nil {
		return fmt.Errorf("employee %s, date of joining: %w", e.Code, err)
	}
	if err := e.LeftOn.Validate(); err != nil {
		return fmt.Errorf("employee %s, date of leaving: %w", e.Code, err)
	}
	if err := e.EPFFrom.Validate(); err != nil {
		return fmt.Errorf("employee %s, in the provident fund from: %w", e.Code, err)
	}
	if err := e.EPSFrom.Validate(); err != nil {
		return fmt.Errorf("employee %s, in the pension scheme from: %w", e.Code, err)
	}
	if !e.JoinedOn.Zero() && !e.LeftOn.Zero() && e.LeftOn.Before(e.JoinedOn) {
		return fmt.Errorf("employee %s left on %s, before they joined on %s", e.Code, e.LeftOn, e.JoinedOn)
	}
	if err := e.Pay.validate(); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if err := validRate("the voluntary provident fund rate", e.VoluntaryPFRateBP); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if err := e.Declarations.validate(cfg.TDS.Limits); err != nil {
		return fmt.Errorf("employee %s: %w", e.Code, err)
	}
	if e.EPSMember && !e.EPFMember {
		return fmt.Errorf("employee %s is marked a member of the pension scheme but not of the "+
			"provident fund; the pension share comes out of the provident fund contribution", e.Code)
	}
	if key := e.PTScheduleKey; key != "" {
		if _, ok := cfg.PT.Schedules[key]; !ok {
			return fmt.Errorf("employee %s is on professional tax schedule %q, which is not in the "+
				"config file", e.Code, key)
		}
	}
	if key := e.Declarations.Regime; key != "" {
		if _, ok := cfg.TDS.Regimes[key]; !ok {
			return fmt.Errorf("employee %s is on tax regime %q, which is not in the config file",
				e.Code, key)
		}
	}
	return nil
}

// validatePAN checks the shape of a permanent account number: five letters,
// four digits, one letter. The shape is all that can be checked offline — this
// tool does not and will not contact the department to verify one.
func validatePAN(pan string) error {
	if pan == "" {
		return nil
	}
	if len(pan) != 10 {
		return fmt.Errorf("the PAN %q is %d characters; a PAN is ten — five letters, four digits, "+
			"then a letter", pan, len(pan))
	}
	for i := 0; i < 5; i++ {
		if pan[i] < 'A' || pan[i] > 'Z' {
			return fmt.Errorf("the PAN %q should start with five letters", pan)
		}
	}
	for i := 5; i < 9; i++ {
		if pan[i] < '0' || pan[i] > '9' {
			return fmt.Errorf("the PAN %q should have four digits after the first five letters", pan)
		}
	}
	if pan[9] < 'A' || pan[9] > 'Z' {
		return fmt.Errorf("the PAN %q should end with a letter", pan)
	}
	return nil
}

func validateDigits(label, value string, min, max int) error {
	if value == "" {
		return nil
	}
	if !allDigits(value) {
		return fmt.Errorf("%s %q should be digits only", label, value)
	}
	if len(value) < min || len(value) > max {
		if min == max {
			return fmt.Errorf("%s %q is %d digits; it should be %d", label, value, len(value), min)
		}
		return fmt.Errorf("%s %q is %d digits; it should be between %d and %d", label, value, len(value), min, max)
	}
	return nil
}

// OnPayrollIn reports whether the employee is on the payroll for a month —
// they joined on or before the end of it and had not left before it began.
// An employee with no date of joining is treated as being on the payroll
// throughout, because a register typed in from a ledger often has no dates.
func (e Employee) OnPayrollIn(m Month) bool {
	if !e.JoinedOn.Zero() && e.JoinedOn.After(m.Last()) {
		return false
	}
	if !e.LeftOn.Zero() && e.LeftOn.Before(m.First()) {
		return false
	}
	return true
}

// PayableDaysIn is how many of the month's days the employee was on the
// payroll for, which is the numerator for a part month on joining or leaving.
func (e Employee) PayableDaysIn(m Month) int {
	if !e.OnPayrollIn(m) {
		return 0
	}
	first, last := 1, m.Days()
	if !e.JoinedOn.Zero() && e.JoinedOn.MonthOf() == m {
		first = e.JoinedOn.Day
	}
	if !e.LeftOn.Zero() && e.LeftOn.MonthOf() == m {
		last = e.LeftOn.Day
	}
	if last < first {
		return 0
	}
	return last - first + 1
}

// MonthlyInput is what changes from month to month: days not worked, and the
// one-off amounts. It is keyed by employee code in a run.
type MonthlyInput struct {
	Code string `json:"code"`

	// LOPDays is days of loss of pay — unpaid absence. Pay is pro-rated over
	// the calendar days of the month, which is the convention this tool uses
	// and states on the payslip; an employer who pays on working days instead
	// should enter the equivalent number of calendar days.
	LOPDays int `json:"lopDays"`

	// Bonus, Arrears and Overtime are paid this month and are part of salary
	// for tax. Whether they are part of wages depends on what they are, so
	// PFEligibleExtras says how much of them is.
	Bonus    Paise `json:"bonus"`
	Arrears  Paise `json:"arrears"`
	Overtime Paise `json:"overtime"`

	// PFEligibleExtras is how much of the extras above counts as wages: for the
	// provident fund, and from December 2025 for state insurance too. Overtime
	// is on the list of excluded items; arrears of basic pay are not. The tool
	// cannot tell which is which, so the employer says.
	PFEligibleExtras Paise `json:"pfEligibleExtras"`

	// Reimbursements are paid with the salary but are not wages and not
	// income — a reimbursed expense. They are added to the net and to nothing
	// else.
	Reimbursements Paise `json:"reimbursements"`

	// OtherDeductions is anything recovered this month: an advance, a loan
	// instalment, a canteen bill. It comes off the net after the statutory
	// deductions.
	OtherDeductions Paise `json:"otherDeductions"`

	Note string `json:"note"`
}

func (i MonthlyInput) validate(m Month) error {
	if i.LOPDays < 0 {
		return fmt.Errorf("employee %s: days of loss of pay cannot be negative", i.Code)
	}
	if i.LOPDays > m.Days() {
		return fmt.Errorf("employee %s: %d days of loss of pay in a month of %d days",
			i.Code, i.LOPDays, m.Days())
	}
	for label, value := range map[string]Paise{
		"the bonus":              i.Bonus,
		"the arrears":            i.Arrears,
		"the overtime":           i.Overtime,
		"the fund-eligible part": i.PFEligibleExtras,
		"the reimbursements":     i.Reimbursements,
		"the other deductions":   i.OtherDeductions,
	} {
		if err := nonNegative(fmt.Sprintf("employee %s: %s", i.Code, label), value); err != nil {
			return err
		}
		if value > MaxMonthlyAmount {
			return fmt.Errorf("employee %s: %s is %s, which is beyond what this tool is for",
				i.Code, label, value)
		}
	}
	if extras := i.Bonus + i.Arrears + i.Overtime; i.PFEligibleExtras > extras {
		return fmt.Errorf("employee %s: %s of the extras is marked as wages but the "+
			"extras come to %s", i.Code, i.PFEligibleExtras, extras)
	}
	if len(i.Note) > MaxTextLen {
		return fmt.Errorf("employee %s: the note is longer than %d characters", i.Code, MaxTextLen)
	}
	return nil
}

// Extras is everything paid on top of the monthly pay structure.
func (i MonthlyInput) Extras() Paise { return i.Bonus + i.Arrears + i.Overtime }
