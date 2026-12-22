package payroll

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// VerifyNotice is attached to every block of rates in the config file and
// shown beside every rate in the interface. It is not decoration: the rates
// below are the ones this tool was written against, and the only figure that
// is correct for a payroll is the one in the circular or Act that is in force
// for the month being paid.
const VerifyNotice = "verify against the current circular"

// ConfigVersion is the shape of the config file, bumped if a field ever has to
// be read differently. A file from an older version still loads; this is here
// so that a future reader can tell what it is looking at.
const ConfigVersion = 1

// Config holds every rate, wage ceiling, threshold and slab the payroll uses.
// Not one of them is a constant in the code. The file is the employer's: they
// are the one who will be assessed, so they are the one who sets the numbers,
// and every block names the instrument its shipped numbers came from so that
// checking one is a matter of reading that instrument rather than guessing
// where the figure came from.
type Config struct {
	Version int    `json:"version"`
	Notice  string `json:"notice"`

	EPF EPFConfig `json:"epf"`
	ESI ESIConfig `json:"esi"`
	PT  PTConfig  `json:"professionalTax"`
	TDS TDSConfig `json:"tds"`
}

// EPFConfig is provident fund, pension and the deposit-linked insurance.
//
// The scheme: Chapter III of the Code on Social Security, 2020, and under it the
// Employees' Provident Funds, Pension and Deposit Linked Insurance Schemes of
// 2026, which replaced the Act of 1952 and its schemes. The employer's share is not all provident fund: part of it
// goes to the pension scheme, and the split is what makes a monthly
// contribution three numbers rather than one.
type EPFConfig struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
	Verify  string `json:"verify"`

	// EmployeeRateBP and EmployerRateBP are each applied to the month's
	// provident fund wages. Twelve per cent applies to most establishments
	// and ten to the classes listed in the notification, so this is a field and
	// not a constant.
	EmployeeRateBP BasisPoints `json:"employeeRateBP"`
	EmployerRateBP BasisPoints `json:"employerRateBP"`

	// PensionRateBP is the slice of the employer's share that goes to the
	// Employees' Pension Scheme instead of to the provident fund. The
	// remainder of the employer's share — EmployerRateBP minus this — goes to
	// the fund. It is applied to the pension wage, which carries its own
	// ceiling.
	PensionRateBP BasisPoints `json:"pensionRateBP"`

	// WageCeiling is the monthly wage above which contributions need not be
	// paid on the excess. An employer and employee may agree to contribute on
	// the full wage instead, which is the per-employee "contributeOnFullWage"
	// option.
	//
	// WageCeiling, PensionWageCeiling and EDLIWageCeiling hold up to the first
	// date in CeilingsFrom, which carries every later set.
	WageCeiling Paise `json:"wageCeiling"`

	// PensionWageCeiling is the ceiling on the pension wage. It is a separate
	// field because an employee contributing on their full wage still has
	// their pension share worked out on the capped wage unless a joint option
	// says otherwise.
	PensionWageCeiling Paise `json:"pensionWageCeiling"`

	// EDLIRateBP and EDLIWageCeiling are the employer's contribution to the
	// Employees' Deposit Linked Insurance Scheme.
	EDLIRateBP      BasisPoints `json:"edliRateBP"`
	EDLIWageCeiling Paise       `json:"edliWageCeiling"`

	// CeilingsFrom is each later set of ceilings with the day it began, oldest
	// first. A month a new set begins inside is worked out day by day.
	CeilingsFrom []EPFCeilings `json:"ceilingsFrom"`

	// AdminChargesRateBP is the administrative charge the employer pays on
	// provident fund wages, with a monthly floor per establishment.
	// EDLIAdminChargesRateBP is the equivalent for the insurance scheme and is
	// shipped at nought because the charge has been waived; set it if a
	// circular reinstates it.
	AdminChargesRateBP     BasisPoints `json:"adminChargesRateBP"`
	AdminChargesMinimum    Paise       `json:"adminChargesMinimum"`
	EDLIAdminChargesRateBP BasisPoints `json:"edliAdminChargesRateBP"`

	// AdminChargesNoMembers is the charge for a month in which an establishment
	// with a code has no contributing member. It is missing from a file saved
	// before the tool knew of it, and the employer is then told so.
	AdminChargesNoMembers *Paise `json:"adminChargesNoMembers"`

	// Rounding takes each contribution to a whole rupee.
	Rounding Rounding `json:"rounding"`
}

// EPFCeilings is one set of provident fund ceilings and the day it began.
type EPFCeilings struct {
	From               Date   `json:"from"`
	WageCeiling        Paise  `json:"wageCeiling"`
	PensionWageCeiling Paise  `json:"pensionWageCeiling"`
	EDLIWageCeiling    Paise  `json:"edliWageCeiling"`
	Source             string `json:"source"`
}

// CeilingsOn is the set of ceilings in force on a day.
func (e EPFConfig) CeilingsOn(d Date) EPFCeilings {
	at := EPFCeilings{
		WageCeiling: e.WageCeiling, PensionWageCeiling: e.PensionWageCeiling, EDLIWageCeiling: e.EDLIWageCeiling,
	}
	for _, later := range e.CeilingsFrom {
		if later.From.After(d) {
			break
		}
		at = later
	}
	return at
}

// ESIConfig is the Employees' State Insurance contribution.
//
// The scheme: Chapter IV of the Code on Social Security, 2020, with the rates in
// rule 19 of the Social Security (Central) Rules, 2026 and the wage limit for
// coverage in S.O. 6339(E) — the figures the Employees' State Insurance
// (Central) Rules, 1950 had before it.
type ESIConfig struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
	Verify  string `json:"verify"`

	EmployeeRateBP BasisPoints `json:"employeeRateBP"`
	EmployerRateBP BasisPoints `json:"employerRateBP"`

	// WageCeiling is the monthly wage up to which an employee is covered.
	// DisabilityWageCeiling is the higher limit for an employee with a
	// disability, where one applies.
	WageCeiling           Paise `json:"wageCeiling"`
	DisabilityWageCeiling Paise `json:"disabilityWageCeiling"`

	// ExemptDailyWage is the average daily wage at or below which an employee
	// is exempt from paying their own share. The employer's share is still
	// payable on the whole wage. Set it to nought to switch the exemption off.
	ExemptDailyWage Paise `json:"exemptDailyWage"`

	// ContinueThroughPeriod carries coverage to the end of the contribution
	// period for an employee whose wages cross the ceiling in the middle of
	// one. Switching it off stops coverage in the
	// month the wage rises, which is not what the rule says; it is here so an
	// employer whose region has been told otherwise can follow what they were
	// told.
	ContinueThroughPeriod bool `json:"continueThroughPeriod"`

	Rounding Rounding `json:"rounding"`
}

// PTSlab is one band of a state's professional tax schedule: everyone whose
// monthly wage is at or below UpTo, and above the previous slab's UpTo, pays
// Amount. A slab with UpTo of nought is the top band and has no upper limit.
type PTSlab struct {
	UpTo   Paise `json:"upTo"`
	Amount Paise `json:"amount"`

	// AdjustMonthAmount replaces Amount in the schedule's adjustment month,
	// for a state that loads one month of the year so the twelve payments add
	// up to the annual figure. Nought means the ordinary amount applies in
	// every month.
	AdjustMonthAmount Paise `json:"adjustMonthAmount"`
}

// PTSchedule is one state's monthly professional tax table.
type PTSchedule struct {
	Label  string `json:"label"`
	Source string `json:"source"`
	Note   string `json:"note"`
	Verify string `json:"verify"`

	Slabs []PTSlab `json:"slabs"`

	// AdjustMonth is the month in which AdjustMonthAmount applies, as a month
	// number, or nought for a schedule where every month is the same.
	AdjustMonth int `json:"adjustMonth"`
}

// PTConfig is professional tax: a state levy, so there is no national table
// and this tool ships none.
//
// The power to levy it is Article 276 of the Constitution of India, and
// Article 276(2) caps it at two thousand five hundred rupees per person per
// year — the one figure that is the same in every state. Each state levies it
// by its own Act, the schedules differ, and several states do not levy it at
// all. The schedule below is therefore the employer's to enter from their own
// state's notified schedule.
type PTConfig struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
	Verify  string `json:"verify"`

	// StateKey selects which entry in Schedules the payroll uses. It is empty
	// in a fresh config and professional tax is then nought, with the payslip
	// saying so, rather than a number nobody entered.
	StateKey string `json:"stateKey"`

	// AnnualCeiling is the Article 276(2) limit, checked against the total
	// deducted in the year so a mistyped schedule cannot quietly exceed it.
	AnnualCeiling Paise `json:"annualCeiling"`

	Schedules map[string]PTSchedule `json:"schedules"`
}

// TaxSlab is one band of an income tax rate schedule: income above the
// previous slab's UpTo and at or below this UpTo is taxed at RateBP. A slab
// with UpTo of nought is the top band.
type TaxSlab struct {
	UpTo   Paise       `json:"upTo"`
	RateBP BasisPoints `json:"rateBP"`
}

// SurchargeSlab is a surcharge band: total income above Above attracts
// RateBP of the income tax, before cess.
type SurchargeSlab struct {
	Above  Paise       `json:"above"`
	RateBP BasisPoints `json:"rateBP"`
}

// Rebate is the rebate of section 156, once section 87A: if total income is at or below
// MaxTotalIncome, the tax is reduced by up to MaxRebate.
type Rebate struct {
	Section        string `json:"section"`
	MaxTotalIncome Paise  `json:"maxTotalIncome"`
	MaxRebate      Paise  `json:"maxRebate"`

	// MarginalRelief holds the tax of somebody just over the rebate ceiling to
	// the amount by which they are over it, so that earning one rupee more
	// cannot cost tens of thousands. The new regime's rebate carries such a
	// relief; whether a given year's rebate does is a matter for that year's
	// Finance Act, which is why this is a field.
	MarginalRelief bool `json:"marginalRelief"`
}

// Regime is one income tax rate schedule and the deductions it allows.
// Which deductions are allowed is as much a part of a regime as its slabs —
// the difference between the two Indian regimes is far more about what may be
// subtracted before the slabs than about the slabs themselves.
type Regime struct {
	Label  string `json:"label"`
	Source string `json:"source"`
	Note   string `json:"note"`
	Verify string `json:"verify"`

	Slabs []TaxSlab `json:"slabs"`

	// StandardDeduction is the standard deduction from salary; TaxLaw has its
	// section, and those of the deductions below, for each Act. It differs between the regimes.
	StandardDeduction Paise `json:"standardDeduction"`

	// AllowProfessionalTax allows the deduction of professional tax paid.
	// AllowChapterVIA allows the Chapter VI-A
	// deductions an employee has declared — 80C, 80D and the rest.
	// AllowHousePropertyLoss allows a declared loss from house property to be
	// set off against salary. AllowEmployerNPS allows the employer's own
	// contribution to a pension scheme under section 80CCD(2).
	AllowProfessionalTax   bool `json:"allowProfessionalTax"`
	AllowChapterVIA        bool `json:"allowChapterVIA"`
	AllowHousePropertyLoss bool `json:"allowHousePropertyLoss"`
	AllowEmployerNPS       bool `json:"allowEmployerNPS"`

	Rebate Rebate `json:"rebate"`

	// Surcharge is shipped empty. See TDSConfig.SurchargeWarnAbove.
	Surcharge []SurchargeSlab `json:"surcharge"`
}

// DeductionLimits caps what an employee may declare, so a declaration that
// would not survive assessment does not quietly reduce the tax deducted.
type DeductionLimits struct {
	Verify string `json:"verify"`

	Section80C          Paise `json:"section80C"`
	Section80CCD1B      Paise `json:"section80CCD1B"`
	Section80D          Paise `json:"section80D"`
	HousePropertySetOff Paise `json:"housePropertySetOff"`
}

// TDSConfig is tax deducted at source on salary.
//
// The obligation: section 392 of the Income-tax Act, 2025, and section 192 of
// the 1961 Act for months to March 2026 — the person paying salary deducts tax "at the average rate of income-tax computed on the basis
// of the rates in force for the financial year in which the payment is made,
// on the estimated income of the assessee under this head for that financial
// year". That is the method this tool implements. The rates in force come from
// the annual Finance Act and are therefore in this file and not in the code.
type TDSConfig struct {
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
	Verify  string `json:"verify"`

	// CessRateBP is the Health and Education Cess charged on income tax plus
	// surcharge, levied by the annual Finance Act.
	CessRateBP BasisPoints `json:"cessRateBP"`
	CessLabel  string      `json:"cessLabel"`

	// Regimes keyed by a name that carries the financial year it was written
	// for, so that a schedule from an earlier year cannot be mistaken for the
	// current one. DefaultRegime is used for an employee who has not chosen.
	Regimes       map[string]Regime `json:"regimes"`
	DefaultRegime string            `json:"defaultRegime"`

	Limits DeductionLimits `json:"limits"`

	// SurchargeWarnAbove is the total income above which this tool refuses to
	// pretend it has computed the tax correctly. No surcharge schedule is
	// shipped, so an employee over this figure produces a warning on the
	// payslip telling the employer to enter the surcharge schedule from the
	// Finance Act for the year. Nought switches the warning off.
	SurchargeWarnAbove Paise `json:"surchargeWarnAbove"`

	Rounding Rounding `json:"rounding"`
}

// DefaultConfig is the file written on first run. Every figure in it is
// labelled with the instrument it came from and with the instruction to check
// it; nothing in it is asserted to be current, because this tool cannot know
// what is current on the day it is run.
//
// Two blocks are deliberately empty. There is no professional tax schedule,
// because that is a state schedule and there is no national one to ship. There
// is no surcharge schedule, because the rates differ between regimes and
// getting them wrong would be worse than not having them: a payroll that needs
// them is told to enter them.
func DefaultConfig() Config {
	noMembers := noMemberAdminCharge
	return Config{
		Version: ConfigVersion,
		Notice: "Every rate, wage ceiling, threshold and slab in this file is yours to set. " +
			"The figures shipped are the ones this tool was written against, each labelled with " +
			"the instrument it came from. " + VerifyNotice + " for the month you are paying, " +
			"and correct anything that has moved. This tool asserts nothing.",

		EPF: EPFConfig{
			Enabled: true,
			Source: "Code on Social Security, 2020, Chapter III; Employees' Provident Funds " +
				"Scheme, 2026, Employees' Pension Scheme, 2026 and Employees' Deposit Linked " +
				"Insurance Scheme, 2026, from 29 June 2026 (before that, the schemes of 1952, 1995 " +
				"and 1976); wage ceiling: S.O. 5109(E), 17 September 2026",
			Verify:                 VerifyNotice,
			EmployeeRateBP:         1200,
			EmployerRateBP:         1200,
			PensionRateBP:          833,
			WageCeiling:            oldEPFCeiling,
			PensionWageCeiling:     oldEPFCeiling,
			EDLIRateBP:             50,
			EDLIWageCeiling:        oldEPFCeiling,
			CeilingsFrom:           []EPFCeilings{shippedCeilings()},
			AdminChargesRateBP:     50,
			AdminChargesMinimum:    Rupees(500),
			EDLIAdminChargesRateBP: 0,
			AdminChargesNoMembers:  &noMembers,
			Rounding:               RoundNearest,
		},

		ESI: ESIConfig{
			Enabled: true,
			Source: "Code on Social Security, 2020, Chapter IV; Social Security (Central) " +
				"Rules, 2026, rule 19 (rates); S.O. 6339(E) (wage limit, 21 November 2026). " +
				"The figures are the ones the Employees' State Insurance (Central) Rules, 1950 " +
				"had before",
			Verify:                VerifyNotice,
			EmployeeRateBP:        75,
			EmployerRateBP:        325,
			WageCeiling:           Rupees(21000),
			DisabilityWageCeiling: Rupees(25000),
			ExemptDailyWage:       Rupees(176),
			ContinueThroughPeriod: true,
			Rounding:              RoundUp,
		},

		PT: PTConfig{
			Enabled: true,
			Source: "Article 276 of the Constitution of India; the professional tax Act of " +
				"the state in which the employee works",
			Verify:        VerifyNotice,
			StateKey:      "",
			AnnualCeiling: Rupees(2500),
			Schedules: map[string]PTSchedule{
				"example-flat": {
					Label:  "EXAMPLE — a two-band state (not any state's schedule)",
					Source: "EXAMPLE ONLY. This is not a citation and not any state's notified schedule.",
					Note: "Shipped to show the shape of a schedule. Replace the figures with your " +
						"own state's notified schedule, or delete this entry. Professional tax is " +
						"levied state by state: the bands, the amounts and whether it is levied at " +
						"all differ, and several states do not levy it.",
					Verify:      VerifyNotice,
					AdjustMonth: 0,
					Slabs: []PTSlab{
						{UpTo: Rupees(25000), Amount: 0},
						{UpTo: 0, Amount: Rupees(200)},
					},
				},
				"example-loaded-last-month": {
					Label:  "EXAMPLE — a state that loads one month (not any state's schedule)",
					Source: "EXAMPLE ONLY. This is not a citation and not any state's notified schedule.",
					Note: "Some states charge a different amount in one month of the year so that " +
						"the twelve monthly deductions add up to the annual figure. adjustMonth is " +
						"that month (2 is February) and adjustMonthAmount is what is charged in it.",
					Verify:      VerifyNotice,
					AdjustMonth: 2,
					Slabs: []PTSlab{
						{UpTo: Rupees(7500), Amount: 0},
						{UpTo: Rupees(10000), Amount: Rupees(175)},
						{UpTo: 0, Amount: Rupees(200), AdjustMonthAmount: Rupees(300)},
					},
				},
			},
		},

		TDS: TDSConfig{
			Enabled: true,
			Source: "Income-tax Act, 2025, section 392 (deduction at the average rate on the " +
				"estimated salary income for the tax year), from April 2026; Income-tax Act, 1961, " +
				"section 192, for months to March 2026; the rates in force come from section 202 " +
				"and the annual Finance Act",
			Verify:        VerifyNotice,
			CessRateBP:    400,
			CessLabel:     "Health and Education Cess",
			DefaultRegime: "new-fy2025-26",
			Rounding:      RoundNearest,

			SurchargeWarnAbove: Rupees(5000000),

			Limits: DeductionLimits{
				Verify:              VerifyNotice,
				Section80C:          Rupees(150000),
				Section80CCD1B:      Rupees(50000),
				Section80D:          Rupees(100000),
				HousePropertySetOff: Rupees(200000),
			},

			Regimes: map[string]Regime{
				"new-fy2025-26": {
					Label: "New regime — schedule for FY 2025-26, the same for tax year 2026-27",
					Source: "Income-tax Act, 2025, section 202(1) (rates), section 19(1) (standard " +
						"deduction) and section 156 (rebate), for tax year 2026-27; Income-tax Act, " +
						"1961, sections 115BAC(1A), 16(ia) and 87A, for FY 2025-26.",
					Note: "The key carries the year the schedule was first written for. The figures " +
						"are the same for FY 2025-26 and tax year 2026-27, and they are not the " +
						"figures for any other year. Copy the entry, rename it for your year and " +
						"put in that year's Finance Act schedule before running a payroll for a " +
						"later year.",
					Verify: VerifyNotice,
					Slabs: []TaxSlab{
						{UpTo: Rupees(400000), RateBP: 0},
						{UpTo: Rupees(800000), RateBP: 500},
						{UpTo: Rupees(1200000), RateBP: 1000},
						{UpTo: Rupees(1600000), RateBP: 1500},
						{UpTo: Rupees(2000000), RateBP: 2000},
						{UpTo: Rupees(2400000), RateBP: 2500},
						{UpTo: 0, RateBP: 3000},
					},
					StandardDeduction:      Rupees(75000),
					AllowProfessionalTax:   false,
					AllowChapterVIA:        false,
					AllowHousePropertyLoss: false,
					AllowEmployerNPS:       true,
					Rebate: Rebate{
						Section:        "87A",
						MaxTotalIncome: Rupees(1200000),
						MaxRebate:      Rupees(60000),
						MarginalRelief: true,
					},
					Surcharge: []SurchargeSlab{},
				},

				"old": {
					Label: "Old regime — the ordinary slab rates for an individual below sixty",
					Source: "Part III of the First Schedule to the annual Finance Act " +
						"(the rates in force for the year). Income-tax Act, 2025: section 19(1) " +
						"(standard deduction and professional tax), Chapter VIII deductions, section " +
						"109 (loss from house property), section 156 (rebate). To March 2026, the " +
						"1961 Act: sections 16(ia), 16(iii), Chapter VI-A, 71 and 87A.",
					Note: "These slabs are the ones that have applied to an individual below sixty " +
						"for several years, but the rates in force are whatever the Finance Act for " +
						"your year says. A resident of sixty or more, or of eighty or more, has a " +
						"higher exemption limit: copy this entry, change the first slab and point " +
						"the employee at the copy.",
					Verify: VerifyNotice,
					Slabs: []TaxSlab{
						{UpTo: Rupees(250000), RateBP: 0},
						{UpTo: Rupees(500000), RateBP: 500},
						{UpTo: Rupees(1000000), RateBP: 2000},
						{UpTo: 0, RateBP: 3000},
					},
					StandardDeduction:      Rupees(50000),
					AllowProfessionalTax:   true,
					AllowChapterVIA:        true,
					AllowHousePropertyLoss: true,
					AllowEmployerNPS:       true,
					Rebate: Rebate{
						Section:        "87A",
						MaxTotalIncome: Rupees(500000),
						MaxRebate:      Rupees(12500),
					},
					Surcharge: []SurchargeSlab{},
				},
			},
		},
	}
}

// Normalise fills in anything a hand-edited file left out, so that a config
// missing a rounding mode or a notice still works instead of behaving oddly.
func (c *Config) Normalise() {
	if c.Version == 0 {
		c.Version = ConfigVersion
	}
	if strings.TrimSpace(c.Notice) == "" {
		c.Notice = DefaultConfig().Notice
	}
	for _, verify := range []*string{&c.EPF.Verify, &c.ESI.Verify, &c.PT.Verify, &c.TDS.Verify, &c.TDS.Limits.Verify} {
		if strings.TrimSpace(*verify) == "" {
			*verify = VerifyNotice
		}
	}
	if c.EPF.Rounding == "" {
		c.EPF.Rounding = RoundNearest
	}
	if c.ESI.Rounding == "" {
		c.ESI.Rounding = RoundUp
	}
	if c.TDS.Rounding == "" {
		c.TDS.Rounding = RoundNearest
	}
	sort.SliceStable(c.EPF.CeilingsFrom, func(i, j int) bool {
		return c.EPF.CeilingsFrom[i].From.Before(c.EPF.CeilingsFrom[j].From)
	})
	if c.PT.Schedules == nil {
		c.PT.Schedules = map[string]PTSchedule{}
	}
	if c.TDS.Regimes == nil {
		c.TDS.Regimes = map[string]Regime{}
	}
	if strings.TrimSpace(c.TDS.CessLabel) == "" {
		c.TDS.CessLabel = "Health and Education Cess"
	}
	for key, schedule := range c.PT.Schedules {
		if strings.TrimSpace(schedule.Verify) == "" {
			schedule.Verify = VerifyNotice
		}
		if strings.TrimSpace(schedule.Label) == "" {
			schedule.Label = key
		}
		sort.SliceStable(schedule.Slabs, ptSlabLess(schedule.Slabs))
		c.PT.Schedules[key] = schedule
	}
	for key, regime := range c.TDS.Regimes {
		if strings.TrimSpace(regime.Verify) == "" {
			regime.Verify = VerifyNotice
		}
		if strings.TrimSpace(regime.Label) == "" {
			regime.Label = key
		}
		if regime.Surcharge == nil {
			regime.Surcharge = []SurchargeSlab{}
		}
		sort.SliceStable(regime.Slabs, taxSlabLess(regime.Slabs))
		c.TDS.Regimes[key] = regime
	}
}

// ptSlabLess and taxSlabLess put a slab list in ascending order with the
// open-ended top band last, whichever order it was typed in.
func ptSlabLess(slabs []PTSlab) func(i, j int) bool {
	return func(i, j int) bool { return slabOrder(slabs[i].UpTo, slabs[j].UpTo) }
}

func taxSlabLess(slabs []TaxSlab) func(i, j int) bool {
	return func(i, j int) bool { return slabOrder(slabs[i].UpTo, slabs[j].UpTo) }
}

func slabOrder(a, b Paise) bool {
	if a == 0 {
		return false
	}
	if b == 0 {
		return true
	}
	return a < b
}

// Validate refuses a config that would produce a wrong payslip rather than an
// obvious error. A rate above a hundred per cent, a slab list with a gap in it
// or a schedule whose top band is closed are all mistakes a hand edit makes,
// and all of them would otherwise be found only by an employee reading their
// payslip.
func (c *Config) Validate() error {
	if err := c.EPF.validate(); err != nil {
		return fmt.Errorf("provident fund: %w", err)
	}
	if err := c.ESI.validate(); err != nil {
		return fmt.Errorf("state insurance: %w", err)
	}
	if err := c.PT.validate(); err != nil {
		return fmt.Errorf("professional tax: %w", err)
	}
	if err := c.TDS.validate(); err != nil {
		return fmt.Errorf("tax deducted at source: %w", err)
	}
	return nil
}

func validRate(label string, rate BasisPoints) error {
	if rate < 0 {
		return fmt.Errorf("%s cannot be negative", label)
	}
	if rate > 10000 {
		return fmt.Errorf("%s is %s per cent, which is more than the whole wage; rates are in "+
			"hundredths of a per cent, so twelve per cent is 1200", label, rate.Percent())
	}
	return nil
}

func (e EPFConfig) validate() error {
	if err := e.Rounding.Validate(); err != nil {
		return err
	}
	for label, rate := range map[string]BasisPoints{
		"the employee's rate":        e.EmployeeRateBP,
		"the employer's rate":        e.EmployerRateBP,
		"the pension share":          e.PensionRateBP,
		"the insurance scheme rate":  e.EDLIRateBP,
		"the administrative charge":  e.AdminChargesRateBP,
		"the insurance admin charge": e.EDLIAdminChargesRateBP,
	} {
		if err := validRate(label, rate); err != nil {
			return err
		}
	}
	if e.PensionRateBP > e.EmployerRateBP {
		return fmt.Errorf("the pension share is %s per cent of wages but the employer's whole "+
			"contribution is only %s per cent; the pension share comes out of the employer's share",
			e.PensionRateBP.Percent(), e.EmployerRateBP.Percent())
	}
	for label, amount := range map[string]Paise{
		"the wage ceiling":           e.WageCeiling,
		"the pension wage ceiling":   e.PensionWageCeiling,
		"the insurance wage ceiling": e.EDLIWageCeiling,
		"the minimum admin charge":   e.AdminChargesMinimum,
	} {
		if err := nonNegative(label, amount); err != nil {
			return err
		}
	}
	if e.AdminChargesNoMembers != nil {
		if err := nonNegative("the admin charge with no member", *e.AdminChargesNoMembers); err != nil {
			return err
		}
	}
	for i, set := range e.CeilingsFrom {
		if set.From.Zero() {
			return fmt.Errorf("a later set of wage ceilings has no \"from\" date")
		}
		if err := set.From.Validate(); err != nil {
			return err
		}
		if i > 0 && set.From == e.CeilingsFrom[i-1].From {
			return fmt.Errorf("two sets of wage ceilings begin on %s", set.From)
		}
		for label, amount := range map[string]Paise{
			"the wage ceiling":           set.WageCeiling,
			"the pension wage ceiling":   set.PensionWageCeiling,
			"the insurance wage ceiling": set.EDLIWageCeiling,
		} {
			if err := nonNegative(fmt.Sprintf("%s from %s", label, set.From), amount); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e ESIConfig) validate() error {
	if err := e.Rounding.Validate(); err != nil {
		return err
	}
	if err := validRate("the employee's rate", e.EmployeeRateBP); err != nil {
		return err
	}
	if err := validRate("the employer's rate", e.EmployerRateBP); err != nil {
		return err
	}
	for label, amount := range map[string]Paise{
		"the wage ceiling":            e.WageCeiling,
		"the disability wage ceiling": e.DisabilityWageCeiling,
		"the exempt daily wage":       e.ExemptDailyWage,
	} {
		if err := nonNegative(label, amount); err != nil {
			return err
		}
	}
	return nil
}

func (p PTConfig) validate() error {
	if err := nonNegative("the annual ceiling", p.AnnualCeiling); err != nil {
		return err
	}
	if key := strings.TrimSpace(p.StateKey); key != "" {
		if _, ok := p.Schedules[key]; !ok {
			return fmt.Errorf("the schedule %q is selected but there is no schedule by that name; "+
				"the ones in the file are %s", key, strings.Join(sortedKeys(p.Schedules), ", "))
		}
	}
	for key, schedule := range p.Schedules {
		if err := schedule.validate(); err != nil {
			return fmt.Errorf("schedule %q: %w", key, err)
		}
	}
	return nil
}

func (s PTSchedule) validate() error {
	if len(s.Slabs) == 0 {
		return nil
	}
	if s.AdjustMonth < 0 || s.AdjustMonth > 12 {
		return fmt.Errorf("the adjustment month is %d; it must be a month number from 1 to 12, "+
			"or 0 for a schedule where every month is the same", s.AdjustMonth)
	}
	previous := Paise(-1)
	for i, slab := range s.Slabs {
		if err := nonNegative(fmt.Sprintf("band %d", i+1), slab.Amount); err != nil {
			return err
		}
		if err := nonNegative(fmt.Sprintf("band %d in the adjustment month", i+1), slab.AdjustMonthAmount); err != nil {
			return err
		}
		if slab.UpTo == 0 {
			if i != len(s.Slabs)-1 {
				return fmt.Errorf("band %d has no upper limit but is not the last band; only the "+
					"top band may be open ended", i+1)
			}
			continue
		}
		if slab.UpTo <= previous {
			return fmt.Errorf("band %d ends at %s, which is not above the band before it", i+1, slab.UpTo)
		}
		previous = slab.UpTo
	}
	if s.Slabs[len(s.Slabs)-1].UpTo != 0 {
		return fmt.Errorf("the top band ends at %s, so a wage above that is in no band at all; "+
			"give the top band an upTo of 0", s.Slabs[len(s.Slabs)-1].UpTo)
	}
	return nil
}

func (t TDSConfig) validate() error {
	if err := t.Rounding.Validate(); err != nil {
		return err
	}
	if err := validRate("the cess", t.CessRateBP); err != nil {
		return err
	}
	for label, amount := range map[string]Paise{
		"the 80C limit":                    t.Limits.Section80C,
		"the 80CCD(1B) limit":              t.Limits.Section80CCD1B,
		"the 80D limit":                    t.Limits.Section80D,
		"the house property set-off limit": t.Limits.HousePropertySetOff,
		"the surcharge warning threshold":  t.SurchargeWarnAbove,
	} {
		if err := nonNegative(label, amount); err != nil {
			return err
		}
	}
	if key := strings.TrimSpace(t.DefaultRegime); key != "" {
		if _, ok := t.Regimes[key]; !ok {
			return fmt.Errorf("the default regime %q is not in the file; the ones that are, are %s",
				key, strings.Join(sortedRegimeKeys(t.Regimes), ", "))
		}
	}
	for key, regime := range t.Regimes {
		if err := regime.validate(); err != nil {
			return fmt.Errorf("regime %q: %w", key, err)
		}
	}
	return nil
}

func (r Regime) validate() error {
	if err := nonNegative("the standard deduction", r.StandardDeduction); err != nil {
		return err
	}
	if err := nonNegative("the rebate ceiling", r.Rebate.MaxTotalIncome); err != nil {
		return err
	}
	if err := nonNegative("the rebate", r.Rebate.MaxRebate); err != nil {
		return err
	}
	if len(r.Slabs) == 0 {
		return fmt.Errorf("there are no slabs; enter the rate schedule from the Finance Act for " +
			"the year, or switch tax deducted at source off")
	}
	previous := Paise(-1)
	for i, slab := range r.Slabs {
		if err := validRate(fmt.Sprintf("the rate in slab %d", i+1), slab.RateBP); err != nil {
			return err
		}
		if slab.UpTo == 0 {
			if i != len(r.Slabs)-1 {
				return fmt.Errorf("slab %d has no upper limit but is not the last; only the top "+
					"slab may be open ended", i+1)
			}
			continue
		}
		if slab.UpTo <= previous {
			return fmt.Errorf("slab %d ends at %s, which is not above the slab before it", i+1, slab.UpTo)
		}
		previous = slab.UpTo
	}
	if r.Slabs[len(r.Slabs)-1].UpTo != 0 {
		return fmt.Errorf("the top slab ends at %s, so income above that is taxed at nothing; "+
			"give the top slab an upTo of 0", r.Slabs[len(r.Slabs)-1].UpTo)
	}
	previousAbove := Paise(-1)
	for i, slab := range r.Surcharge {
		if err := validRate(fmt.Sprintf("the surcharge in band %d", i+1), slab.RateBP); err != nil {
			return err
		}
		if slab.Above <= previousAbove {
			return fmt.Errorf("surcharge band %d starts at %s, which is not above the band before it",
				i+1, slab.Above)
		}
		previousAbove = slab.Above
	}
	return nil
}

func sortedKeys(m map[string]PTSchedule) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return []string{"(none)"}
	}
	return out
}

func sortedRegimeKeys(m map[string]Regime) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return []string{"(none)"}
	}
	return out
}

// PTScheduleKeys lists the schedules in the file, for a form that offers them.
func (c Config) PTScheduleKeys() []string {
	out := make([]string, 0, len(c.PT.Schedules))
	for key := range c.PT.Schedules {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// RegimeKeys lists the regimes in the file, for a form that offers them.
func (c Config) RegimeKeys() []string {
	out := make([]string, 0, len(c.TDS.Regimes))
	for key := range c.TDS.Regimes {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// SelectedPTSchedule is the schedule the payroll will use, and whether one is
// selected at all. Nothing falls back to a default here: an unselected
// schedule means no professional tax and a line on the payslip saying so.
func (c Config) SelectedPTSchedule() (PTSchedule, bool) {
	key := strings.TrimSpace(c.PT.StateKey)
	if key == "" {
		return PTSchedule{}, false
	}
	schedule, ok := c.PT.Schedules[key]
	return schedule, ok
}

// RegimeFor resolves an employee's chosen regime, falling back to the config's
// default where they have not chosen one.
func (c Config) RegimeFor(key string) (string, Regime, bool) {
	name := strings.TrimSpace(key)
	if name == "" {
		name = strings.TrimSpace(c.TDS.DefaultRegime)
	}
	if name == "" {
		return "", Regime{}, false
	}
	regime, ok := c.TDS.Regimes[name]
	return name, regime, ok
}

// MonthMatchesAdjust reports whether a payroll month is the schedule's
// adjustment month.
func (s PTSchedule) MonthMatchesAdjust(m Month) bool {
	return s.AdjustMonth != 0 && time.Month(s.AdjustMonth) == m.Month
}
