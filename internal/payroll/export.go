package payroll

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ECRSeparator is the field separator of the Electronic Challan-cum-Return
// text file the Employees' Provident Fund Organisation accepts.
const ECRSeparator = "#~#"

// ECRHeader names the eleven fields of an ECR line, in order, for the UI and
// for a reader of the file.
//
// This is the layout commonly called ECR 2.0. The portal is the authority on
// its own file format and has changed it before, so the tool writes the file
// and tells you to check the layout against the portal's current specification
// before you upload it.
func ECRHeader() []string {
	return []string{
		"UAN",
		"Member name",
		"Gross wages",
		"EPF wages",
		"EPS wages",
		"EDLI wages",
		"EPF contribution remitted (employee)",
		"EPS contribution remitted",
		"EPF and EPS difference remitted (employer)",
		"NCP days",
		"Refund of advances",
	}
}

// WriteECR writes the month's provident fund return file.
//
// Amounts go in as whole rupees, which is what the file takes. Each
// contribution has already been rounded to a whole rupee by the rounding mode
// in the config, so nothing is lost here; if the mode is "none" the paise are
// dropped in this file only and the payslips keep them, which the tool warns
// about.
func WriteECR(w io.Writer, run RunResult) error {
	for _, line := range run.Lines {
		if !line.EPF.Applicable {
			continue
		}
		fields := []string{
			line.UAN,
			ecrSafe(line.Name),
			strconv.FormatInt(line.EPF.GrossWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.PFWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EPSWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EDLIWages.WholeRupees(), 10),
			strconv.FormatInt((line.EPF.EmployeeShare + line.EPF.VoluntaryShare).WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EmployerPension.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EmployerPF.WholeRupees(), 10),
			strconv.Itoa(line.LOPDays),
			"0",
		}
		if _, err := fmt.Fprintf(w, "%s\n", strings.Join(fields, ECRSeparator)); err != nil {
			return err
		}
	}
	return nil
}

// ecrSafe strips anything from a name that would break a separated file.
func ecrSafe(name string) string {
	cleaned := strings.ReplaceAll(name, ECRSeparator, " ")
	cleaned = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r == '#' || r == '~' {
			return ' '
		}
		return r
	}, cleaned)
	return strings.Join(strings.Fields(cleaned), " ")
}

// ECRPreview is the return file as rows, for showing it in the interface
// before it is downloaded.
func ECRPreview(run RunResult) [][]string {
	out := [][]string{}
	for _, line := range run.Lines {
		if !line.EPF.Applicable {
			continue
		}
		out = append(out, []string{
			line.UAN,
			ecrSafe(line.Name),
			strconv.FormatInt(line.EPF.GrossWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.PFWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EPSWages.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EDLIWages.WholeRupees(), 10),
			strconv.FormatInt((line.EPF.EmployeeShare + line.EPF.VoluntaryShare).WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EmployerPension.WholeRupees(), 10),
			strconv.FormatInt(line.EPF.EmployerPF.WholeRupees(), 10),
			strconv.Itoa(line.LOPDays),
			"0",
		})
	}
	return out
}

// ChallanLine is one figure on a remittance sheet.
type ChallanLine struct {
	Label  string `json:"label"`
	Amount Paise  `json:"amount"`
	Note   string `json:"note"`
}

// Challan is everything that has to be remitted for a month, grouped by who it
// goes to, with the heads each remittance is made under.
//
// The tool computes the amounts. It does not file anything, it is connected to
// no portal, and the due dates are the ones your own office and the current
// circular give you.
type Challan struct {
	Month         string        `json:"month"`
	Quarter       string        `json:"quarter"`
	ESIPeriod     string        `json:"esiPeriod"`
	Establishment Establishment `json:"establishment"`

	EPF      []ChallanLine `json:"epf"`
	EPFTotal Paise         `json:"epfTotal"`
	ESI      []ChallanLine `json:"esi"`
	ESITotal Paise         `json:"esiTotal"`
	PT       []ChallanLine `json:"pt"`
	PTTotal  Paise         `json:"ptTotal"`
	TDS      []ChallanLine `json:"tds"`
	TDSTotal Paise         `json:"tdsTotal"`

	Notes []string `json:"notes"`
}

// BuildChallan turns a run into the remittance sheet.
func BuildChallan(cfg Config, run RunResult) Challan {
	t := run.Totals
	out := Challan{
		Month:         run.MonthLabel,
		Quarter:       QuarterOf(run.Month).Label(),
		ESIPeriod:     run.ESIPeriod,
		Establishment: run.Establishment,
		EPF:           []ChallanLine{},
		ESI:           []ChallanLine{},
		PT:            []ChallanLine{},
		TDS:           []ChallanLine{},
		Notes:         []string{},
	}

	law := TaxLawFor(run.Month)
	if t.PFMembers == 0 && run.AdminNote != "" {
		if t.AdminCharges != 0 {
			out.EPF = append(out.EPF, ChallanLine{Label: "Administrative charges", Amount: t.AdminCharges,
				Note: "fixed charge for a month with no contributing member"})
			out.EPFTotal = t.EPFChallanTotal()
		}
		out.Notes = append(out.Notes, run.AdminNote)
	}
	if t.PFMembers > 0 {
		out.EPF = append(out.EPF,
			ChallanLine{Label: "Provident fund — employees' share", Amount: t.EPFEmployee + t.EPFVoluntary,
				Note: "including voluntary provident fund"},
			ChallanLine{Label: "Provident fund — employer's share", Amount: t.EPFEmployerPF,
				Note: "the employer's contribution less the pension share"},
			ChallanLine{Label: "Pension scheme — employer's share", Amount: t.EPFEmployerEPS,
				Note: pensionSchemeName(run.Month)},
			ChallanLine{Label: "Deposit linked insurance", Amount: t.EDLI,
				Note: insuranceSchemeName(run.Month)},
			ChallanLine{Label: "Administrative charges", Amount: t.AdminCharges,
				Note: fmt.Sprintf("%s per cent of provident fund wages of %s, minimum %s a month",
					cfg.EPF.AdminChargesRateBP.Percent(), t.PFWages, cfg.EPF.AdminChargesMinimum)},
		)
		if t.EDLIAdminCharges != 0 {
			out.EPF = append(out.EPF, ChallanLine{
				Label: "Insurance scheme administrative charges", Amount: t.EDLIAdminCharges})
		}
		out.EPFTotal = t.EPFChallanTotal()
		if run.AdminNote != "" {
			out.Notes = append(out.Notes, run.AdminNote)
		}
		if run.Month == NewEPFCeilingFrom.MonthOf() {
			// True of a month posted on the old ceiling too: it states the rule, not
			// how these figures were reached.
			out.Notes = append(out.Notes, fmt.Sprintf("September 2026 is one return, not two. The wage ceiling is %s "+
				"for days 1 to 16 and %s for days 17 to 30.", oldEPFCeiling, newEPFCeiling))
		}
	}

	if t.ESICovered > 0 {
		out.ESI = append(out.ESI,
			ChallanLine{Label: "State insurance — employees' share", Amount: t.ESIEmployee,
				Note: fmt.Sprintf("%s per cent of wages of %s", cfg.ESI.EmployeeRateBP.Percent(), t.ESIWages)},
			ChallanLine{Label: "State insurance — employer's share", Amount: t.ESIEmployer,
				Note: fmt.Sprintf("%s per cent of wages of %s", cfg.ESI.EmployerRateBP.Percent(), t.ESIWages)},
		)
		out.ESITotal = t.ESIChallanTotal()
	}

	if t.PT != 0 {
		label := "Professional tax deducted"
		note := "state levy under Article 276 of the Constitution of India"
		if schedule, ok := cfg.SelectedPTSchedule(); ok {
			note = schedule.Label
		}
		out.PT = append(out.PT, ChallanLine{Label: label, Amount: t.PT, Note: note})
		out.PTTotal = t.PT
	}

	if t.TDS != 0 {
		out.TDS = append(out.TDS, ChallanLine{
			Label:  "Tax deducted from salary, section " + law.SalaryTDS,
			Amount: t.TDS,
			Note: fmt.Sprintf("to be reported in the quarterly statement for %s; %s; the employee's "+
				"certificate is %s", QuarterOf(run.Month).Label(), law.Return, law.Certificate),
		})
		if run.Month == NewTaxActFrom.MonthOf().Add(-1) {
			out.Notes = append(out.Notes, "This tool takes a month's salary as paid in that month. Salary for "+
				"March 2026 paid on or after 1 April 2026 falls under the Income-tax Act, 2025: section 392 and "+
				"Form 138, not section 192 and Form 24Q.")
		}
		out.TDSTotal = t.TDS
	}

	out.Notes = append(out.Notes,
		"These are the amounts, not the due dates. Each scheme sets its own date for remittance "+
			"and its own interest and damages for being late, and those dates and rates change: "+
			VerifyNotice+", and remit through the scheme's own portal.")
	return out
}

// ---------- CSV ----------

// WritePayrollCSV writes a month's payroll as one row per employee — the sheet
// an accountant actually wants, with the working as columns.
func WritePayrollCSV(w io.Writer, run RunResult) error {
	out := csv.NewWriter(w)
	header := []string{
		"month", "code", "name", "pan", "uan", "esic_number",
		"days_in_month", "days_on_payroll", "lop_days", "paid_days",
		"gross_earned", "pf_wages_earned", "reimbursements",
		"epf_wage_base", "epf_employee", "epf_voluntary", "epf_employer_pf", "eps_employer", "edli_employer",
		"esi_covered", "esi_wages", "esi_employee", "esi_employer",
		"pt_schedule", "pt_amount",
		"tds_regime", "tds_total_income", "tds_annual_tax", "tds_this_month",
		"other_deductions", "total_deductions", "net_pay", "employer_statutory_cost", "cost_to_employer",
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, line := range run.Lines {
		row := []string{
			run.Month.String(), line.Code, line.Name, line.PAN, line.UAN, line.ESICNumber,
			strconv.Itoa(line.MonthDays), strconv.Itoa(line.OnPayroll), strconv.Itoa(line.LOPDays), strconv.Itoa(line.PaidDays),
			line.GrossEarned.Plain(), line.PFWagesEarned.Plain(), line.Reimbursements.Plain(),
			line.EPF.PFWages.Plain(), line.EPF.EmployeeShare.Plain(), line.EPF.VoluntaryShare.Plain(),
			line.EPF.EmployerPF.Plain(), line.EPF.EmployerPension.Plain(), line.EPF.EDLI.Plain(),
			yesNo(line.ESI.Covered), line.ESI.Wages.Plain(), line.ESI.EmployeeShare.Plain(), line.ESI.EmployerShare.Plain(),
			line.PT.ScheduleKey, line.PT.Amount.Plain(),
			line.Tax.RegimeKey, line.Tax.TotalIncome.Plain(), line.Tax.TotalTax.Plain(), line.Tax.ThisMonth.Plain(),
			line.OtherDeductions.Plain(), line.TotalDeductions.Plain(), line.NetPay.Plain(),
			line.EmployerStatCost.Plain(), line.CostToEmployer.Plain(),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// employeeCSVHeader is the shape of the register import and export. It is the
// whole employee record except the free-text note, so a register typed into a
// spreadsheet can be loaded in one go.
func employeeCSVHeader() []string {
	return []string{
		"code", "name", "pan", "uan", "esic_number", "joined_on", "left_on",
		"basic", "dearness_allowance", "retaining_allowance", "house_rent_allowance", "other_allowances",
		"epf_member", "eps_member", "contribute_on_full_wage", "voluntary_pf_percent",
		"has_disability", "exclude_from_esi", "pt_schedule_key", "exclude_from_pt",
		"regime", "section_80c", "section_80ccd1b", "section_80d", "other_chapter_via",
		"house_property_loss", "other_income", "previous_employer_salary", "previous_employer_tds",
		"employer_nps_monthly", "note",
		"epf_from", "eps_from", "other_allowances_as_wages",
	}
}

// WriteEmployeesCSV exports the register.
func WriteEmployeesCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	if err := out.Write(employeeCSVHeader()); err != nil {
		return err
	}
	for _, e := range r.Employees {
		row := []string{
			e.Code, e.Name, e.PAN, e.UAN, e.ESICNumber, e.JoinedOn.String(), e.LeftOn.String(),
			e.Pay.Basic.Plain(), e.Pay.DearnessAllowance.Plain(), e.Pay.RetainingAllowance.Plain(),
			e.Pay.HouseRentAllowance.Plain(), e.Pay.OtherAllowances.Plain(),
			yesNo(e.EPFMember), yesNo(e.EPSMember), yesNo(e.ContributeOnFullWage), e.VoluntaryPFRateBP.Percent(),
			yesNo(e.HasDisability), yesNo(e.ExcludeFromESI), e.PTScheduleKey, yesNo(e.ExcludeFromPT),
			e.Declarations.Regime,
			e.Declarations.Section80C.Plain(), e.Declarations.Section80CCD1B.Plain(),
			e.Declarations.Section80D.Plain(), e.Declarations.OtherChapterVIA.Plain(),
			e.Declarations.HousePropertyLoss.Plain(), e.Declarations.OtherIncome.Plain(),
			e.Declarations.PreviousEmployerSalary.Plain(), e.Declarations.PreviousEmployerTDS.Plain(),
			e.Declarations.EmployerNPSMonthly.Plain(), e.Note,
			e.EPFFrom.String(), e.EPSFrom.String(), optionalPlain(e.Pay.OtherAllowancesAsWages),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// optionalPlain writes a figure nobody has given as a blank, not as nought.
func optionalPlain(p *Paise) string {
	if p == nil {
		return ""
	}
	return p.Plain()
}

// ReadEmployeesCSV reads a register back. A row that cannot be read produces a
// warning naming the line rather than a refused file, because one bad row in a
// spreadsheet of twenty should not cost the other nineteen.
func ReadEmployeesCSV(reader io.Reader) ([]Employee, []string, error) {
	in := csv.NewReader(reader)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true

	rows, err := in.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("that is not a readable CSV file: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("the file is empty")
	}

	index := map[string]int{}
	for i, name := range rows[0] {
		index[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := index["code"]; !ok {
		return nil, nil, fmt.Errorf("the first row should be the column names, starting with \"code\"; " +
			"export the register first to see the shape")
	}

	warnings := []string{}
	out := []Employee{}
	for lineNo, row := range rows[1:] {
		field := func(name string) string {
			at, ok := index[name]
			if !ok || at >= len(row) {
				return ""
			}
			return strings.TrimSpace(row[at])
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		employee, err := employeeFromRow(field)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", lineNo+2, err))
			continue
		}
		out = append(out, employee)
	}
	if len(out) == 0 {
		return nil, warnings, fmt.Errorf("no row in the file could be read as an employee")
	}
	return out, warnings, nil
}

func employeeFromRow(field func(string) string) (Employee, error) {
	money := func(name string) (Paise, error) {
		value, err := ParsePaise(field(name))
		if err != nil {
			return 0, fmt.Errorf("%s: %w", name, err)
		}
		return value, nil
	}
	var e Employee
	e.Code = field("code")
	e.Name = field("name")
	e.PAN = field("pan")
	e.UAN = field("uan")
	e.ESICNumber = field("esic_number")

	var err error
	if e.JoinedOn, err = ParseDate(field("joined_on")); err != nil {
		return Employee{}, fmt.Errorf("joined_on: %w", err)
	}
	if e.LeftOn, err = ParseDate(field("left_on")); err != nil {
		return Employee{}, fmt.Errorf("left_on: %w", err)
	}
	if e.EPFFrom, err = ParseDate(field("epf_from")); err != nil {
		return Employee{}, fmt.Errorf("epf_from: %w", err)
	}
	if e.EPSFrom, err = ParseDate(field("eps_from")); err != nil {
		return Employee{}, fmt.Errorf("eps_from: %w", err)
	}
	if field("other_allowances_as_wages") != "" {
		value, err := money("other_allowances_as_wages")
		if err != nil {
			return Employee{}, err
		}
		e.Pay.OtherAllowancesAsWages = &value
	}
	for name, target := range map[string]*Paise{
		"basic":                    &e.Pay.Basic,
		"dearness_allowance":       &e.Pay.DearnessAllowance,
		"retaining_allowance":      &e.Pay.RetainingAllowance,
		"house_rent_allowance":     &e.Pay.HouseRentAllowance,
		"other_allowances":         &e.Pay.OtherAllowances,
		"section_80c":              &e.Declarations.Section80C,
		"section_80ccd1b":          &e.Declarations.Section80CCD1B,
		"section_80d":              &e.Declarations.Section80D,
		"other_chapter_via":        &e.Declarations.OtherChapterVIA,
		"house_property_loss":      &e.Declarations.HousePropertyLoss,
		"other_income":             &e.Declarations.OtherIncome,
		"previous_employer_salary": &e.Declarations.PreviousEmployerSalary,
		"previous_employer_tds":    &e.Declarations.PreviousEmployerTDS,
		"employer_nps_monthly":     &e.Declarations.EmployerNPSMonthly,
	} {
		value, err := money(name)
		if err != nil {
			return Employee{}, err
		}
		*target = value
	}
	e.EPFMember = truthy(field("epf_member"))
	e.EPSMember = truthy(field("eps_member"))
	e.ContributeOnFullWage = truthy(field("contribute_on_full_wage"))
	e.HasDisability = truthy(field("has_disability"))
	e.ExcludeFromESI = truthy(field("exclude_from_esi"))
	e.ExcludeFromPT = truthy(field("exclude_from_pt"))
	e.PTScheduleKey = field("pt_schedule_key")
	e.Declarations.Regime = field("regime")
	e.Note = field("note")

	if raw := field("voluntary_pf_percent"); raw != "" {
		rate, err := ParsePercent(raw)
		if err != nil {
			return Employee{}, fmt.Errorf("voluntary_pf_percent: %w", err)
		}
		e.VoluntaryPFRateBP = rate
	}
	return e, nil
}

// ParsePercent reads a rate written as a percentage — "12", "0.75", "3.25" —
// into basis points.
func ParsePercent(raw string) (BasisPoints, error) {
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(raw), "%"))
	if text == "" {
		return 0, nil
	}
	value, err := ParsePaise(text)
	if err != nil {
		return 0, fmt.Errorf("%q is not a percentage", raw)
	}
	// ParsePaise gives hundredths of the number, which is exactly basis points
	// for a percentage: 0.75 becomes 75, 12 becomes 1200.
	return BasisPoints(value), nil
}

func truthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "y", "yes", "true", "1", "t":
		return true
	}
	return false
}
