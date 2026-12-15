package payroll

import (
	"fmt"
	"sort"
	"strings"
)

// Establishment is who is paying. The codes here are the ones that go at the
// top of a return, and the tool holds them so that an export is complete
// rather than something to be edited afterwards.
type Establishment struct {
	Name    string `json:"name"`
	Address string `json:"address"`

	// PFCode is the establishment code allotted under the Employees'
	// Provident Funds and Miscellaneous Provisions Act, 1952, and ESICCode the
	// employer's code number under the Employees' State Insurance Act, 1948.
	PFCode   string `json:"pfCode"`
	ESICCode string `json:"esicCode"`

	// TAN is the tax deduction and collection account number, which section
	// 203A of the Income-tax Act, 1961 requires a deductor to quote. PAN is
	// the employer's own permanent account number.
	TAN string `json:"tan"`
	PAN string `json:"pan"`

	// State is where the establishment is, for the professional tax schedule.
	State string `json:"state"`
}

// Normalise trims and cases the identifiers the way the forms want them.
func (e *Establishment) Normalise() {
	e.Name = strings.TrimSpace(e.Name)
	e.Address = strings.TrimSpace(e.Address)
	e.PFCode = strings.ToUpper(strings.TrimSpace(e.PFCode))
	e.ESICCode = strings.TrimSpace(e.ESICCode)
	e.TAN = strings.ToUpper(strings.TrimSpace(e.TAN))
	e.PAN = strings.ToUpper(strings.TrimSpace(e.PAN))
	e.State = strings.TrimSpace(e.State)
}

// Validate checks the shapes that can be checked offline.
func (e Establishment) Validate() error {
	for label, text := range map[string]string{
		"the name":    e.Name,
		"the address": e.Address,
		"the state":   e.State,
	} {
		if len(text) > MaxTextLen*2 {
			return fmt.Errorf("%s is longer than %d characters", label, MaxTextLen*2)
		}
	}
	if err := validatePAN(e.PAN); err != nil {
		return err
	}
	if err := validateTAN(e.TAN); err != nil {
		return err
	}
	for label, text := range map[string]string{
		"the provident fund establishment code": e.PFCode,
		"the insurance employer code":           e.ESICCode,
	} {
		if len(text) > 40 {
			return fmt.Errorf("%s is longer than 40 characters", label)
		}
	}
	return nil
}

// validateTAN checks the shape of a tax deduction account number: four
// letters, five digits, one letter.
func validateTAN(tan string) error {
	if tan == "" {
		return nil
	}
	if len(tan) != 10 {
		return fmt.Errorf("the TAN %q is %d characters; a TAN is ten — four letters, five digits, "+
			"then a letter", tan, len(tan))
	}
	for i := 0; i < 4; i++ {
		if tan[i] < 'A' || tan[i] > 'Z' {
			return fmt.Errorf("the TAN %q should start with four letters", tan)
		}
	}
	for i := 4; i < 9; i++ {
		if tan[i] < '0' || tan[i] > '9' {
			return fmt.Errorf("the TAN %q should have five digits after the first four letters", tan)
		}
	}
	if tan[9] < 'A' || tan[9] > 'Z' {
		return fmt.Errorf("the TAN %q should end with a letter", tan)
	}
	return nil
}

// Register is the whole payroll: who is on it, and what has been paid.
//
// A posted month is frozen. The payslips in it are the ones that were issued
// and the contributions in it are the ones that were remitted, so they are
// stored as computed rather than worked out again from today's config. A rate
// that changes in October does not quietly rewrite what was paid in June, and
// the year-to-date figures the tax projection rests on stay the figures the
// employee was actually taxed on.
type Register struct {
	Establishment Establishment `json:"establishment"`
	Employees     []Employee    `json:"employees"`
	Runs          []PostedRun   `json:"runs"`

	// Drafts are the month-by-month inputs — days of loss of pay, a bonus, a
	// loan instalment — for months that have not been posted. They are saved
	// so that a month half entered on Friday is still half entered on Monday,
	// and so that everything the month produces, the payslips and the return
	// file included, is produced from the same figures.
	Drafts []MonthDraft `json:"drafts"`
}

// MonthDraft is one month's inputs before it is posted.
type MonthDraft struct {
	Month  Month          `json:"month"`
	Inputs []MonthlyInput `json:"inputs"`
}

// PostedRun is a month that has been paid.
type PostedRun struct {
	Month    Month     `json:"month"`
	PostedOn Date      `json:"postedOn"`
	Result   RunResult `json:"result"`
}

// New starts an empty register.
func New() *Register {
	return &Register{Employees: []Employee{}, Runs: []PostedRun{}}
}

// Normalise tidies the register after it is loaded or edited: fields trimmed,
// employees in code order, runs in month order.
func (r *Register) Normalise() {
	r.Establishment.Normalise()
	if r.Employees == nil {
		r.Employees = []Employee{}
	}
	if r.Runs == nil {
		r.Runs = []PostedRun{}
	}
	if r.Drafts == nil {
		r.Drafts = []MonthDraft{}
	}
	for i := range r.Employees {
		r.Employees[i].Normalise()
	}
	sort.SliceStable(r.Employees, func(i, j int) bool { return r.Employees[i].Code < r.Employees[j].Code })
	sort.SliceStable(r.Runs, func(i, j int) bool { return r.Runs[i].Month.Before(r.Runs[j].Month) })
	sort.SliceStable(r.Drafts, func(i, j int) bool { return r.Drafts[i].Month.Before(r.Drafts[j].Month) })
}

// Find returns an employee by code.
func (r *Register) Find(code string) (Employee, bool) {
	wanted := strings.ToUpper(strings.TrimSpace(code))
	for _, e := range r.Employees {
		if e.Code == wanted {
			return e, true
		}
	}
	return Employee{}, false
}

// Put adds an employee or replaces the one with the same code.
func (r *Register) Put(cfg Config, in Employee) (Employee, error) {
	in.Normalise()
	if err := in.Validate(cfg); err != nil {
		return Employee{}, err
	}
	for i, existing := range r.Employees {
		if existing.Code == in.Code {
			// Editing somebody's pay after a month has been posted is
			// ordinary — a rise, a change of declaration. The posted months
			// keep the figures they were posted with; only the months still to
			// be run change.
			r.Employees[i] = in
			return in, nil
		}
	}
	if len(r.Employees) >= MaxEmployees {
		return Employee{}, fmt.Errorf("the register already holds %d employees, which is as many as "+
			"this tool carries", MaxEmployees)
	}
	r.Employees = append(r.Employees, in)
	r.Normalise()
	return in, nil
}

// Remove takes an employee off the register. It refuses while a posted month
// still has a payslip for them, because removing them would leave remitted
// contributions attached to nobody; mark a date of leaving instead.
func (r *Register) Remove(code string) error {
	wanted := strings.ToUpper(strings.TrimSpace(code))
	if month := r.lastPostedMonthFor(wanted); !month.Zero() {
		return fmt.Errorf("%s has a posted payslip for %s, so they cannot be removed from the "+
			"register — put a date of leaving on them instead, which keeps the payslips and takes "+
			"them off future payrolls", wanted, month.Label())
	}
	for i, existing := range r.Employees {
		if existing.Code == wanted {
			r.Employees = append(r.Employees[:i], r.Employees[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no employee with the code %q on the register", code)
}

func (r *Register) lastPostedMonthFor(code string) Month {
	var latest Month
	for _, run := range r.Runs {
		for _, line := range run.Result.Lines {
			if line.Code == code && (latest.Zero() || run.Month.After(latest)) {
				latest = run.Month
			}
		}
	}
	return latest
}

// PostedMonths lists the months that have been paid, in order.
func (r *Register) PostedMonths() []Month {
	out := make([]Month, 0, len(r.Runs))
	for _, run := range r.Runs {
		out = append(out, run.Month)
	}
	return out
}

// LastPostedMonth is the latest month that has been paid.
func (r *Register) LastPostedMonth() Month {
	var latest Month
	for _, run := range r.Runs {
		if latest.Zero() || run.Month.After(latest) {
			latest = run.Month
		}
	}
	return latest
}

// PostedRunFor returns a posted month.
func (r *Register) PostedRunFor(m Month) (PostedRun, bool) {
	for _, run := range r.Runs {
		if run.Month == m {
			return run, true
		}
	}
	return PostedRun{}, false
}

// NextMonth is the month the employer is most likely to want to run: the one
// after the last posted month, or this calendar month if nothing is posted.
func (r *Register) NextMonth() Month {
	last := r.LastPostedMonth()
	if last.Zero() {
		return ThisMonth()
	}
	return last.Add(1)
}

// ---------- year to date, from the posted months only ----------

// YTD is what one employee has been paid and had deducted so far in a
// financial year, before a given month. Every figure in the section 192
// projection and the professional tax cap rests on these, and they come only
// from posted months — a preview of October does not count itself.
type YTD struct {
	Salary          Paise `json:"salary"`
	ProfessionalTax Paise `json:"professionalTax"`
	TDS             Paise `json:"tds"`
	EPFEmployee     Paise `json:"epfEmployee"`
	ESIEmployee     Paise `json:"esiEmployee"`
	Months          int   `json:"months"`
}

// YTDFor sums an employee's posted months in the financial year of m that fall
// before m.
func (r *Register) YTDFor(code string, m Month) YTD {
	fy := FYOf(m)
	var out YTD
	for _, run := range r.Runs {
		if !fy.Contains(run.Month) || !run.Month.Before(m) {
			continue
		}
		for _, line := range run.Result.Lines {
			if line.Code != code {
				continue
			}
			out.Salary += line.TaxableEarnings
			out.ProfessionalTax += line.PT.Amount
			out.TDS += line.Tax.ThisMonth
			out.EPFEmployee += line.EPF.EmployeeTotal()
			out.ESIEmployee += line.ESI.EmployeeShare
			out.Months++
		}
	}
	return out
}

// CoveredEarlierInESIPeriod reports whether an employee was covered for state
// insurance in an earlier posted month of the same contribution period, which
// is what carries coverage past a rise above the wage limit.
func (r *Register) CoveredEarlierInESIPeriod(code string, m Month) bool {
	period := ESIPeriodOf(m)
	for _, run := range r.Runs {
		if !period.Contains(run.Month) || !run.Month.Before(m) {
			continue
		}
		for _, line := range run.Result.Lines {
			if line.Code == code && line.ESI.Covered {
				return true
			}
		}
	}
	return false
}

// ---------- posting ----------

// Post computes a month and freezes it. It refuses to post a month that is
// already posted, and refuses to post out of order, because every year-to-date
// figure — the tax projection, the professional tax cap, the insurance
// contribution period — is a running total of the months before it, and a
// month slipped in behind the others would make all of them wrong.
func (r *Register) Post(cfg Config, m Month, inputs []MonthlyInput, today Date) (RunResult, error) {
	if err := m.Validate(); err != nil {
		return RunResult{}, err
	}
	if _, already := r.PostedRunFor(m); already {
		return RunResult{}, fmt.Errorf("%s has already been posted; unpost it first if it has to be "+
			"run again", m.Label())
	}
	if last := r.LastPostedMonth(); !last.Zero() && !m.After(last) {
		return RunResult{}, fmt.Errorf("%s is before or at %s, which is already posted; months are "+
			"posted in order because every year-to-date figure depends on the ones before it",
			m.Label(), last.Label())
	}
	if inputs == nil {
		inputs = r.Draft(m)
	}
	result, err := r.Compute(cfg, m, inputs)
	if err != nil {
		return RunResult{}, err
	}
	r.ClearDraft(m)
	result.Posted = true
	result.PostedOn = today
	r.Runs = append(r.Runs, PostedRun{Month: m, PostedOn: today, Result: result})
	r.Normalise()
	return result, nil
}

// Unpost removes a posted month and every month after it, because the later
// months were computed on year-to-date figures that included this one.
func (r *Register) Unpost(m Month) ([]Month, error) {
	if _, ok := r.PostedRunFor(m); !ok {
		return nil, fmt.Errorf("%s has not been posted", m.Label())
	}
	var removed []Month
	kept := make([]PostedRun, 0, len(r.Runs))
	for _, run := range r.Runs {
		if run.Month.Before(m) {
			kept = append(kept, run)
			continue
		}
		removed = append(removed, run.Month)
	}
	r.Runs = kept
	sort.SliceStable(removed, func(i, j int) bool { return removed[i].Before(removed[j]) })
	return removed, nil
}

// InputsFor returns the figures a month was or would be run with: the ones it
// was posted with if it is posted, otherwise the saved draft.
func (r *Register) InputsFor(m Month) []MonthlyInput {
	if run, ok := r.PostedRunFor(m); ok {
		return run.Result.Inputs
	}
	return r.Draft(m)
}

// Draft returns the saved inputs for a month that has not been posted.
func (r *Register) Draft(m Month) []MonthlyInput {
	for _, draft := range r.Drafts {
		if draft.Month == m {
			return draft.Inputs
		}
	}
	return nil
}

// SetDraft saves a month's inputs, after checking that each row names somebody
// on the register and is arithmetically possible. A row with nothing in it is
// dropped rather than saved, so the file does not fill with empty rows.
func (r *Register) SetDraft(m Month, inputs []MonthlyInput) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if _, posted := r.PostedRunFor(m); posted {
		return fmt.Errorf("%s has been posted, so its figures are frozen; unpost it to change them",
			m.Label())
	}
	kept := []MonthlyInput{}
	seen := map[string]bool{}
	for _, in := range inputs {
		in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
		if in.Code == "" {
			return fmt.Errorf("an input row has no employee code on it")
		}
		if _, ok := r.Find(in.Code); !ok {
			return fmt.Errorf("the input row for %q names nobody on the register", in.Code)
		}
		if seen[in.Code] {
			return fmt.Errorf("there are two input rows for %s", in.Code)
		}
		seen[in.Code] = true
		if err := in.validate(m); err != nil {
			return err
		}
		if in.LOPDays == 0 && in.Extras() == 0 && in.Reimbursements == 0 &&
			in.OtherDeductions == 0 && strings.TrimSpace(in.Note) == "" {
			continue
		}
		kept = append(kept, in)
	}
	r.ClearDraft(m)
	if len(kept) > 0 {
		r.Drafts = append(r.Drafts, MonthDraft{Month: m, Inputs: kept})
	}
	r.Normalise()
	return nil
}

// ClearDraft forgets a month's saved inputs.
func (r *Register) ClearDraft(m Month) {
	kept := make([]MonthDraft, 0, len(r.Drafts))
	for _, draft := range r.Drafts {
		if draft.Month != m {
			kept = append(kept, draft)
		}
	}
	r.Drafts = kept
}
