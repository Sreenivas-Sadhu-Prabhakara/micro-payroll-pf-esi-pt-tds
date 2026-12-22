package payroll

import "fmt"

// SlabLine is one row of the rate schedule as it was actually applied, so a
// payslip can show the working rather than a single number nobody can check.
type SlabLine struct {
	From   Paise       `json:"from"`
	UpTo   Paise       `json:"upTo"`
	RateBP BasisPoints `json:"rateBP"`
	Income Paise       `json:"income"`
	Tax    Paise       `json:"tax"`
}

// NamedAmount is a labelled figure in the working.
type NamedAmount struct {
	Label  string `json:"label"`
	Amount Paise  `json:"amount"`
}

// TaxEstimate is the whole salary tax computation for one employee for one
// financial year, as it stands in one month.
//
// Section 392(1) of the Income-tax Act, 2025, as section 192(1) of the 1961 Act
// before it: tax is deducted "at the average rate of income-tax computed on the
// basis of the rates in force for the tax year in which the payment is made, on
// the estimated income of the assessee under this head for such year". So the month's deduction
// is not a slice of the month's pay — it is a slice of a projection of the
// whole year, revised every month as the facts change. An employee who gets a
// rise in October sees their deduction jump, because the projection for the
// whole year has moved and the catch-up is spread over the months that are
// left.
type TaxEstimate struct {
	Computed bool   `json:"computed"`
	Reason   string `json:"reason"`

	RegimeKey    string `json:"regimeKey"`
	RegimeLabel  string `json:"regimeLabel"`
	RegimeSource string `json:"regimeSource"`

	FinancialYear   string `json:"financialYear"`
	AssessmentYear  string `json:"assessmentYear"`
	MonthsRemaining int    `json:"monthsRemaining"`

	// The projection.
	SalaryPaidSoFar  Paise `json:"salaryPaidSoFar"`
	SalaryThisMonth  Paise `json:"salaryThisMonth"`
	SalaryProjected  Paise `json:"salaryProjected"`
	PreviousEmployer Paise `json:"previousEmployerSalary"`
	GrossSalary      Paise `json:"grossSalary"`

	// The deductions from salary, in the order the Act takes them.
	StandardDeduction Paise `json:"standardDeduction"`
	ProfessionalTax   Paise `json:"professionalTax"`
	IncomeFromSalary  Paise `json:"incomeFromSalary"`

	OtherIncome         Paise `json:"otherIncome"`
	HousePropertySetOff Paise `json:"housePropertySetOff"`
	GrossTotalIncome    Paise `json:"grossTotalIncome"`

	ChapterVIA       Paise         `json:"chapterVIA"`
	ChapterVIADetail []NamedAmount `json:"chapterVIADetail"`

	TotalIncome Paise `json:"totalIncome"`

	Slabs            []SlabLine `json:"slabs"`
	TaxOnTotalIncome Paise      `json:"taxOnTotalIncome"`
	Rebate           Paise      `json:"rebate"`
	RebateSection    string     `json:"rebateSection"`
	TaxAfterRebate   Paise      `json:"taxAfterRebate"`
	Surcharge        Paise      `json:"surcharge"`
	MarginalRelief   Paise      `json:"marginalRelief"`
	Cess             Paise      `json:"cess"`
	CessLabel        string     `json:"cessLabel"`
	TotalTax         Paise      `json:"totalTax"`

	// What is left to deduct, and this month's share of it.
	DeductedSoFar       Paise `json:"deductedSoFar"`
	PreviousEmployerTDS Paise `json:"previousEmployerTDS"`
	StillToDeduct       Paise `json:"stillToDeduct"`
	ThisMonth           Paise `json:"thisMonth"`

	Warnings []string `json:"warnings"`
	Notes    []string `json:"notes"`
}

// TaxInput is everything the estimate needs that is not in the
// employee record or the config.
type TaxInput struct {
	Month Month

	// SalaryPaidSoFar is the taxable salary already paid in this financial
	// year by this employer, before this month. SalaryThisMonth is this
	// month's. RecurringMonthly is what is expected in each month after this
	// one — the pay structure, without this month's one-off extras, which is
	// what makes the projection a projection rather than twelve times this
	// month.
	SalaryPaidSoFar  Paise
	SalaryThisMonth  Paise
	RecurringMonthly Paise

	// ProfessionalTaxPaidSoFar and ProfessionalTaxThisMonth, plus the expected
	// amount in the months that remain, give the deduction for it.
	ProfessionalTaxSoFar     Paise
	ProfessionalTaxThisMonth Paise
	ProfessionalTaxRecurring Paise

	// DeductedSoFar is the tax already deducted from this employee in this
	// financial year by this employer, before this month.
	DeductedSoFar Paise
}

// EstimateTax runs the computation.
func EstimateTax(cfg Config, e Employee, in TaxInput) TaxEstimate {
	fy := FYOf(in.Month)
	law := TaxLawFor(in.Month)
	out := TaxEstimate{
		FinancialYear:    fy.Label(),
		AssessmentYear:   fy.AssessmentYearLabel(),
		MonthsRemaining:  fy.MonthsRemaining(in.Month),
		CessLabel:        cfg.TDS.CessLabel,
		Warnings:         []string{},
		Notes:            []string{},
		ChapterVIADetail: []NamedAmount{},
		Slabs:            []SlabLine{},
	}

	if !cfg.TDS.Enabled {
		out.Reason = "tax deducted at source is switched off in the config file"
		return out
	}
	key, regime, ok := cfg.RegimeFor(e.Declarations.Regime)
	if !ok {
		out.Reason = fmt.Sprintf("no tax regime is selected; put one in the config file as the "+
			"default, or on the employee. The regimes in the file are %v", cfg.RegimeKeys())
		return out
	}
	out.RegimeKey, out.RegimeLabel, out.RegimeSource = key, regime.Label, regime.Source
	if len(regime.Slabs) == 0 {
		out.Reason = fmt.Sprintf("the regime %q has no rate schedule in the config file", key)
		return out
	}
	if out.MonthsRemaining <= 0 {
		out.Reason = "the payroll month is outside the financial year being projected"
		return out
	}
	out.Computed = true

	// ---- the projection ----
	monthsAfterThis := out.MonthsRemaining - 1
	out.SalaryPaidSoFar = in.SalaryPaidSoFar
	out.SalaryThisMonth = in.SalaryThisMonth
	out.SalaryProjected = in.RecurringMonthly * Paise(monthsAfterThis)
	out.PreviousEmployer = e.Declarations.PreviousEmployerSalary
	out.GrossSalary = out.SalaryPaidSoFar + out.SalaryThisMonth + out.SalaryProjected + out.PreviousEmployer
	if out.PreviousEmployer > 0 {
		out.Notes = append(out.Notes,
			fmt.Sprintf("The previous employer's salary and the tax they deducted have been taken in, which an "+
				"employee who changed jobs during the year furnishes under section %s of the "+
				"%s. Without them the slabs are applied twice from the bottom "+
				"and too little is deducted.", law.PreviousEmployer, law.Act))
	}

	// ---- deductions from salary ----
	out.StandardDeduction = Min(regime.StandardDeduction, Max(out.GrossSalary, 0))
	if regime.AllowProfessionalTax {
		out.ProfessionalTax = in.ProfessionalTaxSoFar + in.ProfessionalTaxThisMonth +
			in.ProfessionalTaxRecurring*Paise(monthsAfterThis)
	} else if in.ProfessionalTaxSoFar+in.ProfessionalTaxThisMonth > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Professional tax is still deducted from the pay but is not deductible from income "+
				"under the regime %q, so it does not reduce the tax.", regime.Label))
	}
	out.IncomeFromSalary = Max(out.GrossSalary-out.StandardDeduction-out.ProfessionalTax, 0)

	// ---- other heads ----
	//
	// Other income the employee has declared is added. A declared loss is not
	// set off, with the one exception the sub-section makes for a loss from
	// house property. The effect of that rule is that a declaration can
	// increase the deduction but cannot reduce it, except for housing-loan
	// interest — which is the one thing most salaried people declare.
	out.OtherIncome = e.Declarations.OtherIncome
	if regime.AllowHousePropertyLoss {
		out.HousePropertySetOff = Min(e.Declarations.HousePropertyLoss, cfg.TDS.Limits.HousePropertySetOff)
		if out.HousePropertySetOff > 0 {
			out.Notes = append(out.Notes, fmt.Sprintf(
				"A loss from house property of %s has been set off against salary, which section "+
					"%s of the %s allows the employer to take into account. "+
					"The set-off against other heads is limited to %s by section %s.",
				out.HousePropertySetOff, law.HouseLoss, law.Act, cfg.TDS.Limits.HousePropertySetOff,
				law.HouseLossLimit))
		}
	} else if e.Declarations.HousePropertyLoss > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The declared loss from house property of %s has not been set off: the regime %q does "+
				"not allow it.", e.Declarations.HousePropertyLoss, regime.Label))
	}
	out.GrossTotalIncome = Max(out.IncomeFromSalary+out.OtherIncome-out.HousePropertySetOff, 0)

	// ---- declared deductions ----
	if regime.AllowChapterVIA {
		for _, item := range []struct {
			label string
			value Paise
			limit Paise
		}{
			{"Section " + law.Savings, e.Declarations.Section80C, cfg.TDS.Limits.Section80C},
			{"Section " + law.OwnPension, e.Declarations.Section80CCD1B, cfg.TDS.Limits.Section80CCD1B},
			{"Section " + law.HealthInsurance, e.Declarations.Section80D, cfg.TDS.Limits.Section80D},
			{"Other " + law.DeductionsChapter + " declared", e.Declarations.OtherChapterVIA, 0},
		} {
			allowed := item.value
			if item.limit > 0 && allowed > item.limit {
				out.Notes = append(out.Notes, fmt.Sprintf(
					"%s was declared at %s and has been limited to %s. %s.",
					item.label, item.value, item.limit, VerifyNotice))
				allowed = item.limit
			}
			if allowed > 0 {
				out.ChapterVIADetail = append(out.ChapterVIADetail, NamedAmount{Label: item.label, Amount: allowed})
				out.ChapterVIA += allowed
			}
		}
	}
	if regime.AllowEmployerNPS && e.Declarations.EmployerNPSMonthly > 0 {
		annual := e.Declarations.EmployerNPSMonthly * 12
		out.ChapterVIADetail = append(out.ChapterVIADetail,
			NamedAmount{Label: "Section " + law.EmployerPension + " — the employer's pension contribution", Amount: annual})
		out.ChapterVIA += annual
		out.Notes = append(out.Notes, fmt.Sprintf("Section %s allows the employer's pension contribution only up to "+
			"14 per cent of salary in the new regime and 10 per cent in the old one. This tool has not checked %s "+
			"against that.", law.EmployerPension, annual))
	}
	if out.ChapterVIA > out.GrossTotalIncome {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The %s deductions come to %s, more than the gross total income of %s, so "+
				"they have been limited to it: these deductions cannot produce a loss.",
			law.DeductionsChapter, out.ChapterVIA, out.GrossTotalIncome))
		out.ChapterVIA = out.GrossTotalIncome
	}

	// ---- total income, to the nearest ten rupees ----
	out.TotalIncome = roundToNearest(Max(out.GrossTotalIncome-out.ChapterVIA, 0), Rupees(10))

	// ---- the rates in force ----
	out.TaxOnTotalIncome, out.Slabs = taxOnSlabs(regime.Slabs, out.TotalIncome)

	out.RebateSection = law.rebateSection(regime.Rebate.Section)
	out.TaxAfterRebate = out.TaxOnTotalIncome
	if regime.Rebate.MaxRebate > 0 && out.TotalIncome <= regime.Rebate.MaxTotalIncome {
		out.Rebate = Min(out.TaxOnTotalIncome, regime.Rebate.MaxRebate)
		out.TaxAfterRebate = out.TaxOnTotalIncome - out.Rebate
	} else if regime.Rebate.MarginalRelief && regime.Rebate.MaxRebate > 0 &&
		regime.Rebate.MaxTotalIncome > 0 && out.TotalIncome > regime.Rebate.MaxTotalIncome {
		excess := out.TotalIncome - regime.Rebate.MaxTotalIncome
		if out.TaxOnTotalIncome > excess {
			relief := out.TaxOnTotalIncome - excess
			out.Rebate = relief
			out.TaxAfterRebate = excess
			out.Notes = append(out.Notes, fmt.Sprintf(
				"Total income of %s is just above the rebate ceiling of %s, so the tax has been "+
					"held to the %s by which it exceeds the ceiling. Marginal relief on the "+
					"section %s rebate.",
				out.TotalIncome, regime.Rebate.MaxTotalIncome, excess, out.RebateSection))
		}
	}

	// ---- surcharge ----
	out.Surcharge, out.MarginalRelief = surchargeOn(regime, out.TotalIncome, out.TaxAfterRebate)
	if len(regime.Surcharge) == 0 && cfg.TDS.SurchargeWarnAbove > 0 &&
		out.TotalIncome > cfg.TDS.SurchargeWarnAbove {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"Total income of %s is above %s and no surcharge schedule is in the config file. This "+
				"tool ships none, because the rates differ between regimes and a guess would be "+
				"worse than nothing. Put the surcharge schedule from the Finance Act for the year "+
				"into the regime, or have this employee's tax worked out elsewhere — the figure "+
				"below is short by the surcharge.",
			out.TotalIncome, cfg.TDS.SurchargeWarnAbove))
	}

	// ---- cess, to the nearest ten rupees ----
	out.Cess = cfg.TDS.CessRateBP.Apply(out.TaxAfterRebate + out.Surcharge)
	out.TotalTax = roundToNearest(out.TaxAfterRebate+out.Surcharge+out.Cess, Rupees(10))

	// ---- this month's deduction ----
	out.DeductedSoFar = in.DeductedSoFar
	out.PreviousEmployerTDS = e.Declarations.PreviousEmployerTDS
	out.StillToDeduct = Max(out.TotalTax-out.DeductedSoFar-out.PreviousEmployerTDS, 0)
	switch {
	case out.StillToDeduct == 0:
		out.ThisMonth = 0
	case out.MonthsRemaining <= 1:
		out.ThisMonth = out.StillToDeduct
	default:
		per := Paise(int64(out.StillToDeduct) / int64(out.MonthsRemaining))
		out.ThisMonth = cfg.TDS.Rounding.Round(per)
	}
	if out.ThisMonth > out.StillToDeduct {
		out.ThisMonth = out.StillToDeduct
	}

	if e.PAN == "" {
		out.Warnings = append(out.Warnings,
			"No permanent account number is on the register for this employee, and the quarterly "+
				"statement cannot be filed without it. "+law.missingPAN())
	}

	return out
}

// taxOnSlabs applies a rate schedule to an amount and returns the tax together
// with the working, band by band.
func taxOnSlabs(slabs []TaxSlab, income Paise) (Paise, []SlabLine) {
	lines := make([]SlabLine, 0, len(slabs))
	var total Paise
	from := Paise(0)
	for _, slab := range slabs {
		upper := slab.UpTo
		if upper == 0 || upper > income {
			upper = income
		}
		inBand := upper - from
		if inBand < 0 {
			inBand = 0
		}
		tax := slab.RateBP.Apply(inBand)
		total += tax
		lines = append(lines, SlabLine{
			From: from, UpTo: slab.UpTo, RateBP: slab.RateBP, Income: inBand, Tax: tax,
		})
		if slab.UpTo == 0 || income <= slab.UpTo {
			break
		}
		from = slab.UpTo
	}
	return total, lines
}

// surchargeOn applies the regime's surcharge bands with marginal relief.
//
// Marginal relief is what stops a rupee of extra income costing thousands at a
// surcharge threshold: the tax plus surcharge on an income just over a
// threshold is held to the tax at the threshold plus the whole of the excess.
// The relief returned is how much was given, for the working.
func surchargeOn(regime Regime, totalIncome, taxAfterRebate Paise) (surcharge, relief Paise) {
	if len(regime.Surcharge) == 0 || taxAfterRebate <= 0 {
		return 0, 0
	}
	band := -1
	for i, slab := range regime.Surcharge {
		if totalIncome > slab.Above {
			band = i
		}
	}
	if band < 0 {
		return 0, 0
	}
	threshold := regime.Surcharge[band].Above
	surcharge = regime.Surcharge[band].RateBP.Apply(taxAfterRebate)

	// The tax at the threshold itself, with the surcharge of the band below if
	// there is one, is the figure the relief is measured against.
	taxAtThreshold, _ := taxOnSlabs(regime.Slabs, threshold)
	if band > 0 {
		taxAtThreshold += regime.Surcharge[band-1].RateBP.Apply(taxAtThreshold)
	}
	ceiling := taxAtThreshold + (totalIncome - threshold)
	if taxAfterRebate+surcharge > ceiling {
		relief = taxAfterRebate + surcharge - ceiling
		if relief > surcharge {
			relief = surcharge
		}
		surcharge -= relief
	}
	return surcharge, relief
}

// roundToNearest rounds an amount to the nearest multiple of step, half up,
// which is how section 516 of the Income-tax Act, 2025, and sections 288A and
// 288B of the 1961 Act before it, round the total income and the tax payable.
func roundToNearest(amount, step Paise) Paise {
	if step <= 0 {
		return amount
	}
	negative := amount < 0
	value := int64(amount)
	if negative {
		value = -value
	}
	remainder := value % int64(step)
	value -= remainder
	if remainder*2 >= int64(step) {
		value += int64(step)
	}
	if negative {
		value = -value
	}
	return Paise(value)
}
