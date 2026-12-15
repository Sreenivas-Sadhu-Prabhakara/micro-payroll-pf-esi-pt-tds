package payroll

import "fmt"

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
	// Employees' Pension Scheme, 1995; EmployerPF is the rest, which goes to
	// the provident fund. EmployerTotal is the two together.
	EmployerTotal   Paise `json:"employerTotal"`
	EmployerPension Paise `json:"employerPension"`
	EmployerPF      Paise `json:"employerPF"`

	// EDLI is the employer's contribution to the Employees' Deposit Linked
	// Insurance Scheme, 1976.
	EDLI Paise `json:"edli"`

	Notes []string `json:"notes"`
}

// ComputeEPF works out a month's provident fund, pension and insurance
// contributions for one employee.
//
// pfWages is basic wages plus dearness allowance plus retaining allowance for
// the month, already reduced for any loss of pay. gross is everything paid,
// which the return carries but does not compute on.
//
// The sequence is the one the scheme runs in. The employee's share and the
// employer's share are both a percentage of the same wage. The employer's
// share then splits: a slice of it goes to the pension scheme, computed on the
// pension wage, and whatever is left of the employer's share goes to the
// provident fund. That is why an employer's provident fund credit is not the
// same as the employee's even though the rates are, and why the return has a
// column called the difference.
func ComputeEPF(cfg EPFConfig, e Employee, pfWages, gross Paise) EPFResult {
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
	out.Applicable = true

	base := pfWages
	if !e.ContributeOnFullWage {
		capped := Clamp(pfWages, cfg.WageCeiling)
		if capped < base {
			out.CeilingApplied = true
			out.Notes = append(out.Notes, fmt.Sprintf(
				"Wages of %s are above the ceiling of %s, so the contribution is computed on the "+
					"ceiling. %s.", pfWages, cfg.WageCeiling, VerifyNotice))
		}
		base = capped
	} else if cfg.WageCeiling > 0 && pfWages > cfg.WageCeiling {
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Contributing on the whole wage of %s by agreement rather than on the ceiling of %s.",
			pfWages, cfg.WageCeiling))
	}
	out.PFWages = base

	out.EmployeeShare = cfg.Rounding.Round(cfg.EmployeeRateBP.Apply(base))
	if e.VoluntaryPFRateBP > 0 {
		out.VoluntaryShare = cfg.Rounding.Round(e.VoluntaryPFRateBP.Apply(base))
		out.Notes = append(out.Notes, fmt.Sprintf(
			"Voluntary provident fund at %s per cent of %s is taken from the employee only; the "+
				"employer's share does not rise with it.", e.VoluntaryPFRateBP.Percent(), base))
	}
	out.EmployerTotal = cfg.Rounding.Round(cfg.EmployerRateBP.Apply(base))

	if e.EPSMember {
		out.EPSWages = Clamp(base, cfg.PensionWageCeiling)
		out.EmployerPension = cfg.Rounding.Round(cfg.PensionRateBP.Apply(out.EPSWages))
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

	out.EDLIWages = Clamp(base, cfg.EDLIWageCeiling)
	out.EDLI = cfg.Rounding.Round(cfg.EDLIRateBP.Apply(out.EDLIWages))

	return out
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
// contributingMembers is used only to decide whether the floor applies at all:
// an establishment with no contributing member in the month has nothing to pay
// a charge on.
func AdminCharges(cfg EPFConfig, totalPFWages Paise, contributingMembers int) (charge, edliCharge Paise, note string) {
	if !cfg.Enabled || contributingMembers == 0 {
		return 0, 0, ""
	}
	charge = cfg.Rounding.Round(cfg.AdminChargesRateBP.Apply(totalPFWages))
	if cfg.AdminChargesMinimum > 0 && charge < cfg.AdminChargesMinimum {
		note = fmt.Sprintf(
			"The administrative charge works out at %s on provident fund wages of %s, which is "+
				"below the monthly minimum of %s, so the minimum applies. %s.",
			charge, totalPFWages, cfg.AdminChargesMinimum, VerifyNotice)
		charge = cfg.AdminChargesMinimum
	}
	edliCharge = cfg.Rounding.Round(cfg.EDLIAdminChargesRateBP.Apply(totalPFWages))
	return charge, edliCharge, note
}
