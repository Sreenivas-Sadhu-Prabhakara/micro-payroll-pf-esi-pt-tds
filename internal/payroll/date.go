package payroll

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Date is a calendar day with no clock and no zone, which is what a date of
// joining is. It serialises as YYYY-MM-DD so the data file stays readable and
// sorts correctly as text.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// NewDate builds a day. It does not check that the day exists in the month;
// Validate does that, so a caller can hold a half-typed date.
func NewDate(year int, month time.Month, day int) Date {
	return Date{Year: year, Month: month, Day: day}
}

// Today is the current local day, the default for "as of".
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// Zero reports a date nobody has filled in.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", d.Year, int(d.Month), d.Day)
}

// Validate rejects a day that does not exist, such as 31 February, which
// time.Date would silently roll forward into March.
func (d Date) Validate() error {
	if d.Zero() {
		return nil
	}
	if d.Year < 1900 || d.Year > 2200 {
		return fmt.Errorf("%s: the year is outside the range this tool works in", d)
	}
	if d.Month < time.January || d.Month > time.December {
		return fmt.Errorf("%d is not a month", int(d.Month))
	}
	if d.Day < 1 || d.Day > DaysIn(d.Year, d.Month) {
		return fmt.Errorf("%s: %s %d has only %d days", d, d.Month, d.Year, DaysIn(d.Year, d.Month))
	}
	return nil
}

// Before and After compare two days.
func (d Date) Before(other Date) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// After reports whether d falls later than other.
func (d Date) After(other Date) bool { return other.Before(d) }

// MonthOf is the payroll month this day falls in.
func (d Date) MonthOf() Month { return Month{Year: d.Year, Month: d.Month} }

// ParseDate reads YYYY-MM-DD, and an empty string as the zero date.
func ParseDate(raw string) (Date, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return Date{}, nil
	}
	parts := strings.Split(text, "-")
	if len(parts) != 3 {
		return Date{}, fmt.Errorf("%q is not a date; write it as YYYY-MM-DD", raw)
	}
	year, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	day, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return Date{}, fmt.Errorf("%q is not a date; write it as YYYY-MM-DD", raw)
	}
	out := NewDate(year, time.Month(month), day)
	if err := out.Validate(); err != nil {
		return Date{}, err
	}
	return out, nil
}

// MarshalJSON and UnmarshalJSON keep a date as a plain string in the file.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads a date from the plain string form.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("a date must be a string like \"2026-04-01\": %w", err)
	}
	parsed, err := ParseDate(text)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// DaysIn is the length of a calendar month, leap years included.
func DaysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// ---------- payroll months ----------

// Month is the unit a payroll run is made in: a calendar month of a year. It
// serialises as YYYY-MM.
type Month struct {
	Year  int
	Month time.Month
}

// NewMonth builds a payroll month.
func NewMonth(year int, month time.Month) Month { return Month{Year: year, Month: month} }

// ThisMonth is the calendar month we are in.
func ThisMonth() Month { return Today().MonthOf() }

// Zero reports a month nobody has chosen.
func (m Month) Zero() bool { return m.Year == 0 && m.Month == 0 }

func (m Month) String() string {
	if m.Zero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month))
}

// Label is the month written for a payslip: "April 2026".
func (m Month) Label() string {
	if m.Zero() {
		return ""
	}
	return fmt.Sprintf("%s %d", m.Month, m.Year)
}

// Validate rejects a month outside the range the tool works in.
func (m Month) Validate() error {
	if m.Zero() {
		return fmt.Errorf("a payroll month is needed")
	}
	if m.Year < 1900 || m.Year > 2200 {
		return fmt.Errorf("%s: the year is outside the range this tool works in", m)
	}
	if m.Month < time.January || m.Month > time.December {
		return fmt.Errorf("%d is not a month", int(m.Month))
	}
	return nil
}

// Days is the number of calendar days in the month, which is the denominator
// for loss-of-pay in the calendar-day convention.
func (m Month) Days() int { return DaysIn(m.Year, m.Month) }

// First and Last are the first and last days of the month.
func (m Month) First() Date { return NewDate(m.Year, m.Month, 1) }

// Last is the final day of the month.
func (m Month) Last() Date { return NewDate(m.Year, m.Month, m.Days()) }

// Before compares two months.
func (m Month) Before(other Month) bool {
	if m.Year != other.Year {
		return m.Year < other.Year
	}
	return m.Month < other.Month
}

// After reports whether m falls later than other.
func (m Month) After(other Month) bool { return other.Before(m) }

// Add moves a number of months forward, or backward for a negative count.
func (m Month) Add(months int) Month {
	total := m.Year*12 + int(m.Month) - 1 + months
	return Month{Year: total / 12, Month: time.Month(total%12 + 1)}
}

// ParseMonth reads YYYY-MM, and also accepts a full date and takes its month.
func ParseMonth(raw string) (Month, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return Month{}, nil
	}
	parts := strings.Split(text, "-")
	if len(parts) == 3 {
		day, err := ParseDate(text)
		if err != nil {
			return Month{}, err
		}
		return day.MonthOf(), nil
	}
	if len(parts) != 2 {
		return Month{}, fmt.Errorf("%q is not a month; write it as YYYY-MM", raw)
	}
	year, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return Month{}, fmt.Errorf("%q is not a month; write it as YYYY-MM", raw)
	}
	out := NewMonth(year, time.Month(month))
	if err := out.Validate(); err != nil {
		return Month{}, err
	}
	return out, nil
}

// MarshalJSON and UnmarshalJSON keep a month as a plain string in the file.
func (m Month) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

// UnmarshalJSON reads a month from the plain string form.
func (m *Month) UnmarshalJSON(raw []byte) error {
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("a month must be a string like \"2026-04\": %w", err)
	}
	parsed, err := ParseMonth(text)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// ---------- the Indian financial year ----------
//
// The year for income tax runs 1 April to 31 March: the "previous year" of the
// Income-tax Act, 1961 and, from April 2026, the "tax year" of the Income-tax
// Act, 2025. Tax on salary is deducted on the estimated income for that year, so every figure the TDS calculation projects
// is a financial-year figure, not a calendar-year one.

// FinancialYear is identified by the calendar year it starts in: FY 2026-27
// is FinancialYear{2026}.
type FinancialYear struct {
	StartYear int `json:"startYear"`
}

// FYOf is the financial year a payroll month falls in.
func FYOf(m Month) FinancialYear {
	if m.Month >= time.April {
		return FinancialYear{StartYear: m.Year}
	}
	return FinancialYear{StartYear: m.Year - 1}
}

// Label is the year written the way a return writes it: "2026-27".
func (f FinancialYear) Label() string {
	return fmt.Sprintf("%d-%02d", f.StartYear, (f.StartYear+1)%100)
}

// AssessmentYearLabel is the year the return for this financial year is filed
// in — section 2(9) of the Income-tax Act, 1961. The 2025 Act has only the tax
// year, so there is none from 2026-27 on.
func (f FinancialYear) AssessmentYearLabel() string {
	if !f.FirstMonth().First().Before(NewTaxActFrom) {
		return ""
	}
	return fmt.Sprintf("%d-%02d", f.StartYear+1, (f.StartYear+2)%100)
}

// FirstMonth and LastMonth are April and the following March.
func (f FinancialYear) FirstMonth() Month { return NewMonth(f.StartYear, time.April) }

// LastMonth is the March the financial year ends in.
func (f FinancialYear) LastMonth() Month { return NewMonth(f.StartYear+1, time.March) }

// Months lists all twelve months of the financial year in order.
func (f FinancialYear) Months() []Month {
	out := make([]Month, 0, 12)
	for i := 0; i < 12; i++ {
		out = append(out, f.FirstMonth().Add(i))
	}
	return out
}

// Contains reports whether a month falls in this financial year.
func (f FinancialYear) Contains(m Month) bool { return FYOf(m) == f }

// Index is the position of a month in the financial year, 0 for April through
// 11 for March, and -1 for a month in another year.
func (f FinancialYear) Index(m Month) int {
	if !f.Contains(m) {
		return -1
	}
	return (m.Year*12 + int(m.Month) - 1) - (f.FirstMonth().Year*12 + int(time.April) - 1)
}

// MonthsRemaining counts this month and every month of the financial year
// after it — the divisor the year's tax is apportioned over.
func (f FinancialYear) MonthsRemaining(m Month) int {
	index := f.Index(m)
	if index < 0 {
		return 0
	}
	return 12 - index
}

// ---------- the ESI contribution period ----------
//
// There are two contribution periods in the year, unchanged under the Code on
// Social Security, 2020 (https://calcguru.in/esi-contribution-period-benefit-period/): 1 April to 30 September, and 1 October to
// 31 March. They matter to the arithmetic because coverage is settled for a
// whole period: an employee whose wages cross the ceiling in the middle of a
// contribution period goes on contributing until that period ends.

// ContributionPeriod is one half of the insurance year.
type ContributionPeriod struct {
	StartYear int        `json:"startYear"`
	Start     time.Month `json:"start"`
}

// ESIPeriodOf is the contribution period a payroll month falls in.
func ESIPeriodOf(m Month) ContributionPeriod {
	if m.Month >= time.April && m.Month <= time.September {
		return ContributionPeriod{StartYear: m.Year, Start: time.April}
	}
	if m.Month >= time.October {
		return ContributionPeriod{StartYear: m.Year, Start: time.October}
	}
	return ContributionPeriod{StartYear: m.Year - 1, Start: time.October}
}

// Label names the period the way ESIC does.
func (c ContributionPeriod) Label() string {
	if c.Start == time.April {
		return fmt.Sprintf("1 April – 30 September %d", c.StartYear)
	}
	return fmt.Sprintf("1 October %d – 31 March %d", c.StartYear, c.StartYear+1)
}

// Months lists the six months of the contribution period in order.
func (c ContributionPeriod) Months() []Month {
	first := NewMonth(c.StartYear, c.Start)
	out := make([]Month, 0, 6)
	for i := 0; i < 6; i++ {
		out = append(out, first.Add(i))
	}
	return out
}

// Contains reports whether a month falls in this contribution period.
func (c ContributionPeriod) Contains(m Month) bool { return ESIPeriodOf(m) == c }

// ---------- quarters, for the quarterly statement of tax deducted ----------

// Quarter is a financial-year quarter, 1 for April–June through 4 for
// January–March. The statement of tax deducted from salary is quarterly;
// TaxLaw has its form for each Act.
type Quarter struct {
	FY     FinancialYear `json:"fy"`
	Number int           `json:"number"`
}

// QuarterOf is the quarter a payroll month falls in.
func QuarterOf(m Month) Quarter {
	fy := FYOf(m)
	return Quarter{FY: fy, Number: fy.Index(m)/3 + 1}
}

// Label names the quarter: "Q4 FY 2025-26 (January–March)", "Q1 tax year
// 2026-27 (April–June)".
func (q Quarter) Label() string {
	spans := [4]string{"April–June", "July–September", "October–December", "January–March"}
	if q.Number < 1 || q.Number > 4 {
		return ""
	}
	year := "FY"
	if !q.FY.FirstMonth().First().Before(NewTaxActFrom) {
		year = "tax year"
	}
	return fmt.Sprintf("Q%d %s %s (%s)", q.Number, year, q.FY.Label(), spans[q.Number-1])
}

// Months lists the three months of the quarter in order.
func (q Quarter) Months() []Month {
	if q.Number < 1 || q.Number > 4 {
		return nil
	}
	first := q.FY.FirstMonth().Add((q.Number - 1) * 3)
	return []Month{first, first.Add(1), first.Add(2)}
}
