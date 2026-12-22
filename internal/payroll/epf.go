package payroll

import (
	"fmt"
	"strings"
)

// EPFResult is a month's provident fund arithmetic for one employee, with
// every figure the Electronic Challan-cum-Return asks for kept separately —
// because the return wants the wage the contribution was computed on, not the
// wage that was paid, and the two differ the moment the ceiling bites.
type EPFResult struct {
	Applicable bool   `json:"applicable"`
	Reason     string `json:"reason"`

	// GrossWages is the whole of what was paid, which the return carries
	// alongside the contribution wages.
	GrossWages Paise `json:"grossWages"`
	// PFWages is the wage the provident fund contribution was computed on,
	// after the ceiling. EPSWages and EDLIWages are the same for the pension
	// and insurance schemes, which carry their own ceilings.
	PFWages   Paise `json:"pfWages"`
	EPSWages  Paise `json:"epsWages"`
	EDLIWages Paise `json:"edliWages"`

	// CeilingApplied says the wage was capped, which is the single most
	// common surprise on an Indian payslip.
	CeilingApplied bool `json:"ceilingApplied"`

	EmployeeShare  Paise `json:"employeeShare"`
	VoluntaryShare Paise `json:"voluntaryShare"`

	// EmployerPension is the part of the employer's share that goes to the
	// Employees' Pension Scheme; EmployerPF is the rest, which goes to
	// the provident fund. EmployerTotal is the two together.
	EmployerTotal   Paise `json:"employerTotal"`
	EmployerPension Paise `json:"employerPension"`
	EmployerPF      Paise `json:"employerPF"`

	// EDLI is the employer's contribution to the Employees' Deposit Linked
	// Insurance Scheme.
	EDLI Paise `json:"edli"`

	Notes []string `json:"notes"`
}

// ComputeEPF works out a month's provident fund, pension and insurance
// contributions for one employee.
//
// pfWages is the month's wages for the fund, already reduced for any loss of
// pay. gross is everything paid,
// which the return carries but does not compute on.
//
// The sequence is the one the scheme runs in. The employee's share and the
// employer's share are both a percentage of the same wage. The employer's
// share then splits: a slice of it goes to the pension scheme, computed on the
// pension wage, and whatever is left of the employer's share goes to the
// provident fund. That is why an employer's provident fund credit is not the
// same as the employee's even though the rates are, and why the return has a
// column called the difference.
//
// The ceiling is the one in force on each day. In a month a new ceiling begins
// inside, each part of the month carries its share of the wage under its own
// ceiling, which is how EPFO worked September 2026 (FAQ, question 7): wages of
// 20,000 are 15,000 x 16/30 + 20,000 x 14/30 = 17,333.33. Somebody made a member
// inside a month contributes for the days from then on.
func ComputeEPF(cfg EPFConfig, e Employee, pfWages, gross Paise, m Month) EPFResult {
	out := EPFResult{GrossWages: gross, Notes: []string{}}

	if !cfg.Enabled {
		out.Reason = "provident fund is switched off in the config file"
		return out
	}
	if !e.EPFMember {
		out.Reason = "not marked a member of the provident fund"
		return out
	}
	if pfWages <= 0 {
		out.Reason = "no provident fund wages this month"
		return out
	}

	parts, days := e.epfParts(cfg, m)
	var base Paise
	fundDays, over, ceilings := 0, false, []string{}
	for _, part := range parts {
		wage := pfWages
		if part.fundDays > 0 && Clamp(pfWages, part.WageCeiling) < pfWages {
			over = true
			if !e.ContributeOnFullWage {
				wage = part.WageCeiling
			}
		}
		base += prorate(wage, part.fundDays, days)
		fundDays += part.fundDays
		ceilings = append(ceilings, fmt.Sprintf("%s for %d days", part.WageCeiling, part.days))
		out.EDLIWages += prorate(Clamp(wage, part.EDLIWageCeiling), part.fundDays, days)
		if e.EPSMember {
			out.EPSWages += prorate(Clamp(wage, part.PensionWageCeiling), part.pensionDays, days)
		}
	}
	if fundDays == 0 {
		out.EPSWages, out.EDLIWages = 0, 0
		out.Reason = fmt.Sprintf("in the provident fund only from %s", e.EPFFrom)
		return out
	}
	out.Applicable = true
	if fundDays < days {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"In the provident fund from %s, so the contribution is on %d of %d days.", e.EPFFrom, fundDays, days))
	}
	switch {
	case over && e.ContributeOnFullWage:
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Contributing on the whole wage of %s by agreement rather than on the ceiling of %s.",
			pfWages, parts[len(parts)-1].WageCeiling))
	case over && len(parts) == 1:
		out.CeilingApplied = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Wages of %s are above the ceiling of %s, so the contribution is computed on the "+
				"ceiling. %s.", pfWages, parts[0].WageCeiling, VerifyNotice))
	case over:
		out.CeilingApplied = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"The wage ceiling changed inside this month: %s. Each part of the month carries its "+
				"share of the wages of %s under its own ceiling, which gives %s.",
			strings.Join(ceilings, ", then "), pfWages, base))
	case len(parts) == 1 && parts[0].WageCeiling > 0:
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Wages of %s are within the ceiling of %s.", pfWages, parts[0].WageCeiling))
	}
	out.PFWages = base

	out.EmployeeShare = cfg.Rounding.Share(cfg.EmployeeRateBP, base)
	if e.VoluntaryPFRateBP > 0 {
		out.VoluntaryShare = cfg.Rounding.Share(e.VoluntaryPFRateBP, base)
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Voluntary provident fund at %s per cent of %s is taken from the employee only; the "+
				"employer's share does not rise with it.", e.VoluntaryPFRateBP.Percent(), base))
	}
	out.EmployerTotal = cfg.Rounding.Share(cfg.EmployerRateBP, base)

	if e.EPSMember {
		out.EmployerPension = cfg.Rounding.Share(cfg.PensionRateBP, out.EPSWages)
		if out.EmployerPension > out.EmployerTotal {
			// A config where the pension share exceeds the whole employer
			// share is rejected by Validate; this guard is for the case where
			// a lower pension ceiling has not saved it, so the fund credit can
			// never go negative.
			out.Notes = append(out.Notes, fmt.Sprintf(
				"The pension share of %s is more than the employer's whole contribution of %s, so "+
					"it has been held at the contribution. Check the rates in the config file.",
				out.EmployerPension, out.EmployerTotal))
			out.EmployerPension = out.EmployerTotal
		}
	} else {
		out.Notes = append(out.Notes,
			"Not a member of the pension scheme, so the whole of the employer's share goes to the "+
				"provident fund.")
	}
	out.EmployerPF = out.EmployerTotal - out.EmployerPension

	out.EDLI = cfg.Rounding.Share(cfg.EDLIRateBP, out.EDLIWages)

	return out
}

// epfPart is a run of days in a month under one set of ceilings: how many of
// them the employee was on the payroll, in the fund and in the pension scheme.
type epfPart struct {
	EPFCeilings
	days, fundDays, pensionDays int
}

// epfParts splits the employee's days on the payroll by the ceilings in force.
// Loss of pay is not split: the tool is told how many days, not which.
func (e Employee) epfParts(cfg EPFConfig, m Month) (parts []epfPart, days int) {
	for day := 1; day <= m.Days(); day++ {
		date := NewDate(m.Year, m.Month, day)
		if (!e.JoinedOn.Zero() && date.Before(e.JoinedOn)) || (!e.LeftOn.Zero() && date.After(e.LeftOn)) {
			continue
		}
		at := cfg.CeilingsOn(date)
		if len(parts) == 0 || parts[len(parts)-1].EPFCeilings != at {
			parts = append(parts, epfPart{EPFCeilings: at})
		}
		part := &parts[len(parts)-1]
		days++
		part.days++
		if !date.Before(e.EPFFrom) {
			part.fundDays++
			if !date.Before(e.EPSFrom) {
				part.pensionDays++
			}
		}
	}
	return parts, days
}

// EmployeeTotal is everything taken from the employee's pay for the schemes.
func (r EPFResult) EmployeeTotal() Paise { return r.EmployeeShare + r.VoluntaryShare }

// EmployerCost is everything the employer pays for this employee, leaving out
// the administrative charge, which is levied on the establishment and not on
// the employee.
func (r EPFResult) EmployerCost() Paise { return r.EmployerTotal + r.EDLI }

// AdminCharges is the establishment's administrative charge for a month: a
// rate on the total provident fund wages of every contributing member, with a
// monthly floor. It is not per employee, which is why it is computed from the
// run's total rather than inside ComputeEPF.
//
// contributingMembers decides which floor applies: an establishment with a code
// and no contributing member in the month pays a smaller fixed charge. One with
// no code is outside the fund and pays none.
func AdminCharges(cfg EPFConfig, totalPFWages Paise, contributingMembers int, hasCode bool) (charge, edliCharge Paise, note string) {
	if !cfg.Enabled || (contributingMembers == 0 && !hasCode) {
		return 0, 0, ""
	}
	if contributingMembers == 0 {
		if cfg.AdminChargesNoMembers == nil {
			return 0, 0, fmt.Sprintf("Nobody contributed to the provident fund this month. An establishment "+
				"with a provident fund code still owes a charge, ₹%s, and your rate file has no figure for "+
				"it, so none is shown here. Take the current figures with the button at the top of the page.",
				noMemberAdminCharge)
		}
		return *cfg.AdminChargesNoMembers, 0, fmt.Sprintf("Nobody contributed to the provident fund this "+
			"month. The establishment has a provident fund code, so the charge for a month with no "+
			"contributing member applies: %s. %s.", *cfg.AdminChargesNoMembers, VerifyNotice)
	}
	charge = cfg.Rounding.Share(cfg.AdminChargesRateBP, totalPFWages)
	if cfg.AdminChargesMinimum > 0 && charge < cfg.AdminChargesMinimum {
		note = fmt.Sprintf(
			"The administrative charge works out at %s on provident fund wages of %s, which is "+
				"below the monthly minimum of %s, so the minimum applies. %s.",
			charge, totalPFWages, cfg.AdminChargesMinimum, VerifyNotice)
		charge = cfg.AdminChargesMinimum
	}
	edliCharge = cfg.Rounding.Share(cfg.EDLIAdminChargesRateBP, totalPFWages)
	return charge, edliCharge, note
}
