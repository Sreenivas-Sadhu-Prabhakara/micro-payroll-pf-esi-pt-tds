package payroll

import "fmt"

// PTResult is a month's professional tax for one employee.
type PTResult struct {
	Applicable bool   `json:"applicable"`
	Reason     string `json:"reason"`

	// ScheduleKey and ScheduleLabel name the schedule the amount came from, so
	// a payslip can say which state's table was used rather than leaving the
	// employee to wonder.
	ScheduleKey    string `json:"scheduleKey"`
	ScheduleLabel  string `json:"scheduleLabel"`
	ScheduleSource string `json:"scheduleSource"`

	Wages  Paise `json:"wages"`
	Amount Paise `json:"amount"`

	// BandUpTo is the upper limit of the band the wage fell in, nought for the
	// open-ended top band. BandIndex is its position, counted from one.
	BandUpTo  Paise `json:"bandUpTo"`
	BandIndex int   `json:"bandIndex"`

	// AdjustMonth is set where the schedule charges a different amount in this
	// month of the year.
	AdjustMonth bool `json:"adjustMonth"`

	// PaidSoFar is what has already been deducted in the year, and CapApplied
	// is set where the Article 276(2) annual ceiling has reduced this month's
	// amount.
	PaidSoFar  Paise `json:"paidSoFar"`
	CapApplied bool  `json:"capApplied"`

	Notes []string `json:"notes"`
}

// ComputeProfessionalTax looks a month's wage up in a state schedule.
//
// Professional tax is a state levy. Article 276 of the Constitution of India
// gives a state the power to tax professions, trades, callings and employments,
// and Article 276(2) caps the total at two thousand five hundred rupees per
// person per year. Everything else — the bands, the amounts, the month a state
// loads, whether the state levies it at all — is in that state's own Act, and
// this tool ships no state's schedule. The employer enters their own.
//
// paidSoFar is what has already been deducted from this employee in the year,
// so the annual cap can be enforced against the total rather than against one
// month.
func ComputeProfessionalTax(cfg PTConfig, scheduleKey string, schedule PTSchedule, haveSchedule bool, e Employee, wages Paise, m Month, paidSoFar Paise) PTResult {
	out := PTResult{Wages: wages, PaidSoFar: paidSoFar, ScheduleKey: scheduleKey, Notes: []string{}}

	if !cfg.Enabled {
		out.Reason = "professional tax is switched off in the config file"
		return out
	}
	if e.ExcludeFromPT {
		out.Reason = "marked as exempt in the register"
		return out
	}
	if !haveSchedule {
		out.Reason = "no state schedule is selected, so nothing is deducted — professional tax is " +
			"a state levy and this tool ships no state's schedule. Put your state's notified " +
			"schedule in the config file and select it."
		return out
	}
	out.ScheduleLabel = schedule.Label
	out.ScheduleSource = schedule.Source
	if len(schedule.Slabs) == 0 {
		out.Reason = fmt.Sprintf("the schedule %q has no bands in it", scheduleKey)
		return out
	}
	if wages <= 0 {
		out.Reason = "no wages this month"
		return out
	}

	index, slab, found := bandFor(schedule.Slabs, wages)
	if !found {
		out.Reason = fmt.Sprintf("a wage of %s falls in no band of the schedule %q", wages, scheduleKey)
		return out
	}
	out.Applicable = true
	out.BandIndex = index + 1
	out.BandUpTo = slab.UpTo

	out.Amount = slab.Amount
	if schedule.MonthMatchesAdjust(m) && slab.AdjustMonthAmount != 0 {
		out.Amount = slab.AdjustMonthAmount
		out.AdjustMonth = true
		out.Notes = append(out.Notes, fmt.Sprintf(
			"This schedule charges %s in %s rather than the usual %s.",
			out.Amount, m.Month, slab.Amount))
	}

	if cfg.AnnualCeiling > 0 {
		room := cfg.AnnualCeiling - paidSoFar
		if room < 0 {
			room = 0
		}
		if out.Amount > room {
			out.Notes = append(out.Notes, fmt.Sprintf(
				"%s has already been deducted this year and Article 276(2) of the Constitution "+
					"caps professional tax at %s a year, so this month's deduction is held at %s "+
					"instead of %s.", paidSoFar, cfg.AnnualCeiling, room, out.Amount))
			out.Amount = room
			out.CapApplied = true
		}
	}

	return out
}

// bandFor finds the band a wage falls in: the first band whose upper limit is
// at or above the wage, or the open-ended top band.
func bandFor(slabs []PTSlab, wages Paise) (int, PTSlab, bool) {
	for i, slab := range slabs {
		if slab.UpTo == 0 || wages <= slab.UpTo {
			return i, slab, true
		}
	}
	return 0, PTSlab{}, false
}

// ScheduleForEmployee picks the professional tax schedule that applies to an
// employee: their own if they work in another state, otherwise the register's.
func ScheduleForEmployee(cfg Config, e Employee) (key string, schedule PTSchedule, ok bool) {
	if e.PTScheduleKey != "" {
		schedule, ok = cfg.PT.Schedules[e.PTScheduleKey]
		return e.PTScheduleKey, schedule, ok
	}
	schedule, ok = cfg.SelectedPTSchedule()
	return cfg.PT.StateKey, schedule, ok
}
