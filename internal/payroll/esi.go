package payroll

import "fmt"

// ESIResult is a month's state insurance arithmetic for one employee.
type ESIResult struct {
	Covered bool   `json:"covered"`
	Reason  string `json:"reason"`

	// Wages is the wage the contribution is computed on. There is no ceiling
	// on the contribution: the wage limit decides whether an employee
	// is covered at all, and a covered employee contributes on the whole wage.
	// That is the opposite of how the provident fund ceiling works and it
	// catches people out.
	Wages Paise `json:"wages"`

	EmployeeShare Paise `json:"employeeShare"`
	EmployerShare Paise `json:"employerShare"`

	// EmployeeExempt is set where the employee's average daily wage is at or
	// below the exemption figure, so the employee pays nothing and the
	// employer pays its whole share.
	EmployeeExempt bool `json:"employeeExempt"`

	// ContinuedThroughPeriod is set where the employee's wage has gone above
	// the ceiling but coverage continues to the end of the contribution
	// period.
	ContinuedThroughPeriod bool `json:"continuedThroughPeriod"`

	// Period is the contribution period the month falls in.
	Period      ContributionPeriod `json:"period"`
	PeriodLabel string             `json:"periodLabel"`

	Notes []string `json:"notes"`
}

// ComputeESI works out a month's state insurance contribution for one
// employee.
//
// wages is what the contribution is computed on: from December 2025 wages as
// section 2(88) of the Code on Social Security, 2020 defines them, and before
// that the whole of the month's pay, as section 2(22) of the 1948 Act had it.
// coverageWages is what is held against the limit: the same, without the
// month's overtime, bonus and arrears, so that one good month does not put
// anybody out of cover. coveredEarlierInPeriod says whether this employee was
// covered in an earlier month of the same contribution period, which decides
// whether coverage continues after a rise above the ceiling.
//
// monthDays is the length of the wage period, used only for the average daily
// wage the exemption turns on.
func ComputeESI(cfg ESIConfig, e Employee, wages, coverageWages Paise, m Month, monthDays int, coveredEarlierInPeriod bool) ESIResult {
	period := ESIPeriodOf(m)
	out := ESIResult{Period: period, PeriodLabel: period.Label(), Wages: wages, Notes: []string{}}

	if !cfg.Enabled {
		out.Reason = "state insurance is switched off in the config file"
		return out
	}
	if e.ExcludeFromESI {
		out.Reason = "marked as not coverable in the register"
		return out
	}
	if wages <= 0 {
		out.Reason = "no wages this month"
		return out
	}

	ceiling := cfg.WageCeiling
	if e.HasDisability && cfg.DisabilityWageCeiling > 0 {
		ceiling = cfg.DisabilityWageCeiling
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The higher wage limit of %s for an employee with a disability has been applied. %s.",
			ceiling, VerifyNotice))
	}

	switch {
	case ceiling <= 0 || coverageWages <= ceiling:
		out.Covered = true
		if ceiling > 0 && wages > ceiling {
			out.Notes = append(out.Notes, fmt.Sprintf(
				"This month's overtime, bonus or arrears take the wages to %s, above the limit of %s. "+
					"Cover is decided on the regular monthly pay, %s, so it goes on.",
				wages, ceiling, coverageWages))
		}
	case cfg.ContinueThroughPeriod && coveredEarlierInPeriod:
		out.Covered = true
		out.ContinuedThroughPeriod = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Wages of %s are above the limit of %s, but the employee was covered earlier in the "+
				"contribution period %s, so contributions continue on the whole wage until the "+
				"period ends. %s.",
			coverageWages, ceiling, period.Label(), esiRule(m, "proviso to rule 50")))
	default:
		out.Reason = fmt.Sprintf("wages of %s are above the limit of %s for the contribution period %s",
			coverageWages, ceiling, period.Label())
		return out
	}

	out.EmployerShare = cfg.Rounding.Round(cfg.EmployerRateBP.Apply(wages))

	if cfg.ExemptDailyWage > 0 && monthDays > 0 {
		averageDaily := Paise(int64(wages) / int64(monthDays))
		if averageDaily <= cfg.ExemptDailyWage {
			out.EmployeeExempt = true
			out.Notes = append(out.Notes, fmt.Sprintf(
				"An average daily wage of %s is at or below the exemption figure of %s, so the "+
					"employee pays nothing and the employer pays its whole share. %s. %s.",
				averageDaily, cfg.ExemptDailyWage, esiRule(m, "rule 52"), VerifyNotice))
		}
	}
	if !out.EmployeeExempt {
		out.EmployeeShare = cfg.Rounding.Round(cfg.EmployeeRateBP.Apply(wages))
	}

	return out
}

// Total is the whole contribution for the employee, both shares.
func (r ESIResult) Total() Paise { return r.EmployeeShare + r.EmployerShare }
