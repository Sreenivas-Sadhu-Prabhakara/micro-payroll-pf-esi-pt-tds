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

// monthlyRatedDays turns monthly pay into an average daily wage, however long the
// month and however many days were worked: Social Security (Central) Rules, 2026,
// rule 2(1)(h), as in the Rules of 1950.
const monthlyRatedDays = 26

// ComputeESI works out a month's state insurance contribution for one
// employee.
//
// wages is what the contribution is computed on: from December 2025 wages as
// section 2(88) of the Code on Social Security, 2020 defines them, and before
// that the whole of the month's pay, as section 2(22) of the 1948 Act had it.
// monthlyWages is what is held against the limit, and against the exemption for
// the lowest paid: the wages of an ordinary full month, without overtime, bonus
// and arrears, so that one good month does not put anybody out of cover, and
// with nothing off for unpaid days or a late start. The limit is an amount a
// month, and section 2(88) counts what would be payable if the terms of
// employment were fulfilled. coveredEarlierInPeriod says whether this employee was
// covered in an earlier month of the same contribution period, which decides
// whether coverage continues after a rise above the ceiling.
func ComputeESI(cfg ESIConfig, e Employee, wages, monthlyWages Paise, m Month, coveredEarlierInPeriod bool) ESIResult {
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

	ceiling := cfg.ceilingFor(e)
	if e.HasDisability && cfg.DisabilityWageCeiling > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The higher wage limit of %s for an employee with a disability has been applied. The employer's share "+
				"is shown in full. The Central Government can bear it for up to three years (rule 19(2) of the Social "+
				"Security (Central) Rules, 2026): ask your ESIC office. %s.",
			ceiling, VerifyNotice))
	}

	switch {
	case ceiling <= 0 || monthlyWages <= ceiling:
		out.Covered = true
		if ceiling > 0 && wages > ceiling {
			out.Notes = append(out.Notes, fmt.Sprintf(
				"This month's overtime, bonus or arrears take the wages to %s, above the limit of %s. "+
					"Cover is decided on the regular monthly pay, %s, so it goes on.",
				wages, ceiling, monthlyWages))
		}
	case cfg.ContinueThroughPeriod && coveredEarlierInPeriod:
		out.Covered = true
		out.ContinuedThroughPeriod = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Wages of %s are above the limit of %s, but the employee was covered earlier in the "+
				"contribution period %s, so contributions continue on the whole wage until the "+
				"period ends. %s.",
			monthlyWages, ceiling, period.Label(), esiRule(m, "proviso to rule 50")))
	default:
		out.Reason = fmt.Sprintf("wages of %s for a full month are above the limit of %s for the contribution period %s",
			monthlyWages, ceiling, period.Label())
		return out
	}

	out.EmployerShare = cfg.Rounding.Share(cfg.EmployerRateBP, wages)

	if cfg.ExemptDailyWage > 0 && monthlyWages <= cfg.ExemptDailyWage*monthlyRatedDays {
		out.EmployeeExempt = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The average daily wage is %s, a full month's wages of %s over 26 days. That is at or below the "+
				"exemption figure of %s, so the employee pays nothing and the employer pays its whole share. %s. %s.",
			monthlyWages/monthlyRatedDays, monthlyWages, cfg.ExemptDailyWage, esiRule(m, "rule 52"), VerifyNotice))
	}
	if !out.EmployeeExempt {
		out.EmployeeShare = cfg.Rounding.Share(cfg.EmployeeRateBP, wages)
	}

	return out
}

// ceilingFor is the wage limit that decides this employee's cover.
func (c ESIConfig) ceilingFor(e Employee) Paise {
	if e.HasDisability && c.DisabilityWageCeiling > 0 {
		return c.DisabilityWageCeiling
	}
	return c.WageCeiling
}

// Total is the whole contribution for the employee, both shares.
func (r ESIResult) Total() Paise { return r.EmployeeShare + r.EmployerShare }
