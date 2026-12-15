package payroll

import (
	"fmt"
	"sort"
	"strings"
)

// Payslip is one employee's month: what was earned, what was deducted and why,
// and what was left. Every statutory figure keeps its own working inside it,
// so the payslip can show how a number was arrived at rather than only what it
// came to.
type Payslip struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	PAN        string `json:"pan"`
	UAN        string `json:"uan"`
	ESICNumber string `json:"esicNumber"`

	Month     Month `json:"month"`
	MonthDays int   `json:"monthDays"`
	OnPayroll int   `json:"onPayrollDays"`
	LOPDays   int   `json:"lopDays"`
	PaidDays  int   `json:"paidDays"`
	PartMonth bool  `json:"partMonth"`

	// Earnings is the pay structure as earned this month, pro-rated for any
	// part month or loss of pay, plus whatever was paid on top.
	Earnings []NamedAmount `json:"earnings"`
	// GrossEarned is everything that counts as pay. Reimbursements are not in
	// it: a reimbursed expense is not wages and not income, and putting it in
	// the gross would inflate every statutory base at once.
	GrossEarned    Paise `json:"grossEarned"`
	Reimbursements Paise `json:"reimbursements"`
	// PFWagesEarned is basic plus dearness plus retaining allowance as earned,
	// plus whatever part of the extras the employer marked as fund wages.
	PFWagesEarned Paise `json:"pfWagesEarned"`
	// TaxableEarnings is what goes into the section 192 projection: the gross,
	// without reimbursements.
	TaxableEarnings Paise `json:"taxableEarnings"`

	EPF EPFResult   `json:"epf"`
	ESI ESIResult   `json:"esi"`
	PT  PTResult    `json:"pt"`
	Tax TaxEstimate `json:"tax"`

	OtherDeductions  Paise  `json:"otherDeductions"`
	TotalDeductions  Paise  `json:"totalDeductions"`
	NetPay           Paise  `json:"netPay"`
	EmployerStatCost Paise  `json:"employerStatutoryCost"`
	CostToEmployer   Paise  `json:"costToEmployer"`
	Note             string `json:"note"`

	Warnings []string `json:"warnings"`
}

// Deductions lists what came off the pay, for a payslip's deduction column.
func (p Payslip) Deductions() []NamedAmount {
	out := []NamedAmount{}
	if p.EPF.EmployeeShare != 0 {
		out = append(out, NamedAmount{Label: "Provident fund — employee's share", Amount: p.EPF.EmployeeShare})
	}
	if p.EPF.VoluntaryShare != 0 {
		out = append(out, NamedAmount{Label: "Voluntary provident fund", Amount: p.EPF.VoluntaryShare})
	}
	if p.ESI.EmployeeShare != 0 {
		out = append(out, NamedAmount{Label: "State insurance — employee's share", Amount: p.ESI.EmployeeShare})
	}
	if p.PT.Amount != 0 {
		out = append(out, NamedAmount{Label: "Professional tax", Amount: p.PT.Amount})
	}
	if p.Tax.ThisMonth != 0 {
		out = append(out, NamedAmount{Label: "Tax deducted at source, section 192", Amount: p.Tax.ThisMonth})
	}
	if p.OtherDeductions != 0 {
		out = append(out, NamedAmount{Label: "Other deductions", Amount: p.OtherDeductions})
	}
	return out
}

// EmployerContributions lists what the employer pays on top of the salary for
// this employee, which is the figure a small employer budgets from and almost
// never sees on a payslip.
func (p Payslip) EmployerContributions() []NamedAmount {
	out := []NamedAmount{}
	if p.EPF.EmployerPF != 0 {
		out = append(out, NamedAmount{Label: "Provident fund — employer's share", Amount: p.EPF.EmployerPF})
	}
	if p.EPF.EmployerPension != 0 {
		out = append(out, NamedAmount{Label: "Pension scheme — employer's share", Amount: p.EPF.EmployerPension})
	}
	if p.EPF.EDLI != 0 {
		out = append(out, NamedAmount{Label: "Deposit linked insurance", Amount: p.EPF.EDLI})
	}
	if p.ESI.EmployerShare != 0 {
		out = append(out, NamedAmount{Label: "State insurance — employer's share", Amount: p.ESI.EmployerShare})
	}
	return out
}

// RunTotals is a month added up, which is what the remittances are made from.
type RunTotals struct {
	Headcount       int   `json:"headcount"`
	GrossEarned     Paise `json:"grossEarned"`
	Reimbursements  Paise `json:"reimbursements"`
	NetPay          Paise `json:"netPay"`
	OtherDeductions Paise `json:"otherDeductions"`

	PFMembers        int   `json:"pfMembers"`
	PFWages          Paise `json:"pfWages"`
	EPSWages         Paise `json:"epsWages"`
	EDLIWages        Paise `json:"edliWages"`
	EPFEmployee      Paise `json:"epfEmployee"`
	EPFVoluntary     Paise `json:"epfVoluntary"`
	EPFEmployerPF    Paise `json:"epfEmployerPF"`
	EPFEmployerEPS   Paise `json:"epfEmployerEPS"`
	EDLI             Paise `json:"edli"`
	AdminCharges     Paise `json:"adminCharges"`
	EDLIAdminCharges Paise `json:"edliAdminCharges"`

	ESICovered  int   `json:"esiCovered"`
	ESIWages    Paise `json:"esiWages"`
	ESIEmployee Paise `json:"esiEmployee"`
	ESIEmployer Paise `json:"esiEmployer"`

	PTEmployees int   `json:"ptEmployees"`
	PT          Paise `json:"pt"`

	TDS Paise `json:"tds"`

	EmployerStatCost Paise `json:"employerStatutoryCost"`
	CostToEmployer   Paise `json:"costToEmployer"`
}

// EPFChallanTotal is what goes to the provident fund organisation for the
// month: both shares of the fund, the pension share, the insurance scheme and
// the administrative charges.
func (t RunTotals) EPFChallanTotal() Paise {
	return t.EPFEmployee + t.EPFVoluntary + t.EPFEmployerPF + t.EPFEmployerEPS +
		t.EDLI + t.AdminCharges + t.EDLIAdminCharges
}

// ESIChallanTotal is what goes to the insurance corporation for the month.
func (t RunTotals) ESIChallanTotal() Paise { return t.ESIEmployee + t.ESIEmployer }

// RunResult is a whole month's payroll.
type RunResult struct {
	Month      Month  `json:"month"`
	MonthLabel string `json:"monthLabel"`
	MonthDays  int    `json:"monthDays"`

	FinancialYear  string `json:"financialYear"`
	AssessmentYear string `json:"assessmentYear"`
	Quarter        string `json:"quarter"`
	ESIPeriod      string `json:"esiPeriod"`

	Establishment Establishment `json:"establishment"`

	Inputs []MonthlyInput `json:"inputs"`
	Lines  []Payslip      `json:"lines"`
	Totals RunTotals      `json:"totals"`

	// AdminNote explains the administrative charge if the monthly minimum has
	// taken over from the rate.
	AdminNote string `json:"adminNote"`

	// Skipped names the employees who were not on the payroll this month, so
	// a short run is explained rather than merely short.
	Skipped []NamedReason `json:"skipped"`

	Warnings []string `json:"warnings"`
	Notice   string   `json:"notice"`

	Posted   bool `json:"posted"`
	PostedOn Date `json:"postedOn"`
}

// NamedReason is an employee and why they are not in the run.
type NamedReason struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Compute runs a month's payroll without posting it. The same function
// computes a preview and a posted month, so what is previewed is what is
// posted.
func (r *Register) Compute(cfg Config, m Month, inputs []MonthlyInput) (RunResult, error) {
	if err := m.Validate(); err != nil {
		return RunResult{}, err
	}
	if err := cfg.Validate(); err != nil {
		return RunResult{}, fmt.Errorf("the config file: %w", err)
	}
	if err := r.Establishment.Validate(); err != nil {
		return RunResult{}, fmt.Errorf("the establishment: %w", err)
	}

	byCode := map[string]MonthlyInput{}
	for _, in := range inputs {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if in.Code == "" {
			return RunResult{}, fmt.Errorf("a month's input row has no employee code on it")
		}
		if _, ok := r.Find(in.Code); !ok {
			return RunResult{}, fmt.Errorf("the input row for %q names nobody on the register", in.Code)
		}
		if _, duplicate := byCode[in.Code]; duplicate {
			return RunResult{}, fmt.Errorf("there are two input rows for %s", in.Code)
		}
		if err := in.validate(m); err != nil {
			return RunResult{}, err
		}
		byCode[in.Code] = in
	}

	quarter := QuarterOf(m)
	fy := FYOf(m)
	out := RunResult{
		Month:          m,
		MonthLabel:     m.Label(),
		MonthDays:      m.Days(),
		FinancialYear:  fy.Label(),
		AssessmentYear: fy.AssessmentYearLabel(),
		Quarter:        quarter.Label(),
		ESIPeriod:      ESIPeriodOf(m).Label(),
		Establishment:  r.Establishment,
		Inputs:         []MonthlyInput{},
		Lines:          []Payslip{},
		Skipped:        []NamedReason{},
		Warnings:       []string{},
		Notice:         cfg.Notice,
	}

	for _, employee := range r.Employees {
		if !employee.OnPayrollIn(m) {
			reason := "joined after this month"
			if !employee.LeftOn.Zero() && employee.LeftOn.Before(m.First()) {
				reason = fmt.Sprintf("left on %s", employee.LeftOn)
			}
			out.Skipped = append(out.Skipped, NamedReason{Code: employee.Code, Name: employee.Name, Reason: reason})
			continue
		}
		input := byCode[employee.Code]
		input.Code = employee.Code
		slip := r.payslip(cfg, employee, m, input)
		if slip.PaidDays == 0 {
			out.Skipped = append(out.Skipped, NamedReason{
				Code: employee.Code, Name: employee.Name,
				Reason: fmt.Sprintf("no paid days — %d days on the payroll, %d of them loss of pay",
					slip.OnPayroll, slip.LOPDays),
			})
			continue
		}
		out.Inputs = append(out.Inputs, input)
		out.Lines = append(out.Lines, slip)
	}

	out.Totals = totalise(out.Lines)
	charge, edliCharge, note := AdminCharges(cfg.EPF, out.Totals.PFWages, out.Totals.PFMembers)
	out.Totals.AdminCharges, out.Totals.EDLIAdminCharges, out.AdminNote = charge, edliCharge, note
	out.Totals.EmployerStatCost += charge + edliCharge
	out.Totals.CostToEmployer += charge + edliCharge

	out.Warnings = gatherWarnings(cfg, out)
	sort.SliceStable(out.Lines, func(i, j int) bool { return out.Lines[i].Code < out.Lines[j].Code })
	return out, nil
}

// payslip computes one employee's month.
func (r *Register) payslip(cfg Config, e Employee, m Month, in MonthlyInput) Payslip {
	days := m.Days()
	onPayroll := e.PayableDaysIn(m)
	paid := onPayroll - in.LOPDays
	if paid < 0 {
		paid = 0
	}

	slip := Payslip{
		Code: e.Code, Name: e.Name, PAN: e.PAN, UAN: e.UAN, ESICNumber: e.ESICNumber,
		Month: m, MonthDays: days, OnPayroll: onPayroll, LOPDays: in.LOPDays, PaidDays: paid,
		PartMonth:       paid != days,
		Reimbursements:  in.Reimbursements,
		OtherDeductions: in.OtherDeductions,
		Note:            in.Note,
		Earnings:        []NamedAmount{},
		Warnings:        []string{},
	}
	if paid == 0 {
		return slip
	}

	earned := func(label string, full Paise) Paise {
		value := prorate(full, paid, days)
		if value != 0 {
			slip.Earnings = append(slip.Earnings, NamedAmount{Label: label, Amount: value})
		}
		return value
	}
	basic := earned("Basic", e.Pay.Basic)
	da := earned("Dearness allowance", e.Pay.DearnessAllowance)
	retaining := earned("Retaining allowance", e.Pay.RetainingAllowance)
	hra := earned("House rent allowance", e.Pay.HouseRentAllowance)
	other := earned("Other allowances", e.Pay.OtherAllowances)

	for _, extra := range []NamedAmount{
		{Label: "Bonus", Amount: in.Bonus},
		{Label: "Arrears", Amount: in.Arrears},
		{Label: "Overtime", Amount: in.Overtime},
	} {
		if extra.Amount != 0 {
			slip.Earnings = append(slip.Earnings, extra)
		}
	}

	slip.GrossEarned = basic + da + retaining + hra + other + in.Extras()
	slip.PFWagesEarned = basic + da + retaining + in.PFEligibleExtras
	slip.TaxableEarnings = slip.GrossEarned

	if slip.PartMonth {
		slip.Warnings = append(slip.Warnings, fmt.Sprintf(
			"Paid for %d of the %d days in %s. Pay has been pro-rated over calendar days; if your "+
				"establishment pro-rates over working days instead, enter the equivalent number of "+
				"calendar days.", paid, days, m.Label()))
	}

	// ---- the schemes, in the order they are computed ----
	slip.EPF = ComputeEPF(cfg.EPF, e, slip.PFWagesEarned, slip.GrossEarned)
	slip.ESI = ComputeESI(cfg.ESI, e, slip.GrossEarned, m, days, r.CoveredEarlierInESIPeriod(e.Code, m))

	ptKey, ptSchedule, havePT := ScheduleForEmployee(cfg, e)
	ytd := r.YTDFor(e.Code, m)
	slip.PT = ComputeProfessionalTax(cfg.PT, ptKey, ptSchedule, havePT, e, slip.GrossEarned, m, ytd.ProfessionalTax)

	// The professional tax expected in each month that remains, for the
	// section 16(iii) projection: this month's amount, which is the only
	// honest estimate available in a schedule that bands on the wage.
	slip.Tax = EstimateTax(cfg, e, TaxInput{
		Month:                    m,
		SalaryPaidSoFar:          ytd.Salary,
		SalaryThisMonth:          slip.TaxableEarnings,
		RecurringMonthly:         e.Pay.Gross(),
		ProfessionalTaxSoFar:     ytd.ProfessionalTax,
		ProfessionalTaxThisMonth: slip.PT.Amount,
		ProfessionalTaxRecurring: slip.PT.Amount,
		DeductedSoFar:            ytd.TDS,
	})

	slip.TotalDeductions = slip.EPF.EmployeeTotal() + slip.ESI.EmployeeShare + slip.PT.Amount +
		slip.Tax.ThisMonth + slip.OtherDeductions
	slip.NetPay = slip.GrossEarned + slip.Reimbursements - slip.TotalDeductions
	slip.EmployerStatCost = slip.EPF.EmployerCost() + slip.ESI.EmployerShare
	slip.CostToEmployer = slip.GrossEarned + slip.Reimbursements + slip.EmployerStatCost

	if slip.NetPay < 0 {
		slip.Warnings = append(slip.Warnings, fmt.Sprintf(
			"The deductions of %s come to more than the pay of %s, so the net is negative. Check "+
				"the other deductions — a loan instalment usually has to be spread.",
			slip.TotalDeductions, slip.GrossEarned+slip.Reimbursements))
	}
	slip.Warnings = append(slip.Warnings, slip.Tax.Warnings...)
	return slip
}

// prorate works out part of a month's pay: amount × paid ÷ days, rounded half
// up to the paise. Integer arithmetic throughout, so twelve part months of the
// same salary add up to the same figure however they are split.
func prorate(amount Paise, paid, days int) Paise {
	if days <= 0 || paid <= 0 {
		return 0
	}
	if paid >= days {
		return amount
	}
	product := int64(amount) * int64(paid)
	return Paise((product + int64(days)/2) / int64(days))
}

func totalise(lines []Payslip) RunTotals {
	var t RunTotals
	for _, line := range lines {
		t.Headcount++
		t.GrossEarned += line.GrossEarned
		t.Reimbursements += line.Reimbursements
		t.NetPay += line.NetPay
		t.OtherDeductions += line.OtherDeductions

		if line.EPF.Applicable {
			t.PFMembers++
			t.PFWages += line.EPF.PFWages
			t.EPSWages += line.EPF.EPSWages
			t.EDLIWages += line.EPF.EDLIWages
			t.EPFEmployee += line.EPF.EmployeeShare
			t.EPFVoluntary += line.EPF.VoluntaryShare
			t.EPFEmployerPF += line.EPF.EmployerPF
			t.EPFEmployerEPS += line.EPF.EmployerPension
			t.EDLI += line.EPF.EDLI
		}
		if line.ESI.Covered {
			t.ESICovered++
			t.ESIWages += line.ESI.Wages
			t.ESIEmployee += line.ESI.EmployeeShare
			t.ESIEmployer += line.ESI.EmployerShare
		}
		if line.PT.Amount != 0 {
			t.PTEmployees++
			t.PT += line.PT.Amount
		}
		t.TDS += line.Tax.ThisMonth
		t.EmployerStatCost += line.EmployerStatCost
		t.CostToEmployer += line.CostToEmployer
	}
	return t
}

// gatherWarnings collects the things the employer should look at before
// paying, once rather than per payslip.
func gatherWarnings(cfg Config, run RunResult) []string {
	out := []string{}
	if _, ok := cfg.SelectedPTSchedule(); !ok && cfg.PT.Enabled {
		out = append(out, "No professional tax schedule is selected in the config file, so no "+
			"professional tax has been deducted from anybody. Professional tax is a state levy and "+
			"this tool ships no state's schedule: put your own state's notified schedule into the "+
			"config file and select it, or switch professional tax off if your state does not levy it.")
	}
	if cfg.TDS.Enabled {
		if _, _, ok := cfg.RegimeFor(""); !ok {
			out = append(out, "No default tax regime is set in the config file, so no tax has been "+
				"deducted at source.")
		}
	}
	missingPAN, missingUAN, missingESIC := []string{}, []string{}, []string{}
	for _, line := range run.Lines {
		if line.PAN == "" && line.Tax.ThisMonth > 0 {
			missingPAN = append(missingPAN, line.Code)
		}
		if line.UAN == "" && line.EPF.Applicable {
			missingUAN = append(missingUAN, line.Code)
		}
		if line.ESICNumber == "" && line.ESI.Covered {
			missingESIC = append(missingESIC, line.Code)
		}
	}
	if len(missingPAN) > 0 {
		out = append(out, fmt.Sprintf("Tax is being deducted from %s but no permanent account "+
			"number is on the register for them. Section 206AA of the Income-tax Act, 1961 requires "+
			"a higher rate where the deductee has not furnished one, and this tool has not applied "+
			"any higher rate.", strings.Join(missingPAN, ", ")))
	}
	if len(missingUAN) > 0 {
		out = append(out, fmt.Sprintf("No universal account number for %s, who are contributing to "+
			"the provident fund. The return file is keyed on it and their lines will be rejected.",
			strings.Join(missingUAN, ", ")))
	}
	if len(missingESIC) > 0 {
		out = append(out, fmt.Sprintf("No insurance number for %s, who are covered for state "+
			"insurance.", strings.Join(missingESIC, ", ")))
	}
	if run.Establishment.PFCode == "" && run.Totals.PFMembers > 0 {
		out = append(out, "No provident fund establishment code is set, so the return file has "+
			"nothing to be filed under.")
	}
	if run.Establishment.ESICCode == "" && run.Totals.ESICovered > 0 {
		out = append(out, "No insurance employer code is set.")
	}
	if run.Establishment.TAN == "" && run.Totals.TDS > 0 {
		out = append(out, "Tax is being deducted but no tax deduction account number is set. "+
			"Section 203A of the Income-tax Act, 1961 requires a deductor to quote one.")
	}
	return out
}
