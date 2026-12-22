// Package payroll computes Indian statutory payroll — provident fund, state
// insurance, professional tax and tax deducted at source — for a small
// employer, from rates the employer supplies.
//
// Nothing in this package decides what a rate, ceiling, threshold or slab is.
// Every one of them arrives in a Config the employer owns and edits, and every
// one of them carries the name of the instrument it came from and an
// instruction to check it against the current circular. The package's job is
// the arithmetic and the sequencing, which do not change from year to year;
// the numbers do, and they belong to the person who will be assessed on them.
package payroll

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Paise is money in whole paise — one hundredth of a rupee. Every amount in
// this package is an integer count of paise and never a binary float, so a
// salary that is added up twelve times and then apportioned over twelve months
// comes back to the same number it started as.
type Paise int64

// Rupees converts whole rupees to Paise. It is the constructor for the figures
// an employer types in, which are almost always whole rupees.
func Rupees(n int64) Paise { return Paise(n * 100) }

// String renders an amount the way a payslip does: grouped in the Indian
// convention (last three digits, then pairs) with two decimal places, and no
// currency symbol, because a CSV column should carry a number.
func (p Paise) String() string {
	negative := p < 0
	value := int64(p)
	if negative {
		value = -value
	}
	whole := value / 100
	frac := value % 100

	digits := strconv.FormatInt(whole, 10)
	var grouped string
	if len(digits) <= 3 {
		grouped = digits
	} else {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		grouped = strings.Join(parts, ",") + "," + tail
	}

	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped, frac)
}

// Plain renders an amount as a bare decimal with no grouping, for a file that
// another program will read — an ECR line, a challan sheet, a CSV cell.
func (p Paise) Plain() string {
	negative := p < 0
	value := int64(p)
	if negative {
		value = -value
	}
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/100, value%100)
}

// WholeRupees returns the amount as a count of whole rupees, truncating any
// paise. It is only for the files that will not accept a decimal — the EPFO's
// challan return wants whole rupees — and a caller should have rounded the
// amount to a whole rupee before reaching for it.
func (p Paise) WholeRupees() int64 { return int64(p) / 100 }

// ParsePaise reads an amount written as rupees, with or without a decimal
// part, with or without commas: "15000", "15,000", "15000.50", "₹15,000.5".
// It is deliberately strict about anything else, because a misread amount is a
// wrong payslip rather than a visible error.
func ParsePaise(raw string) (Paise, error) {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, "₹", "")
	text = strings.ReplaceAll(text, "Rs.", "")
	text = strings.ReplaceAll(text, "Rs", "")
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}

	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}

	whole, frac, hasFrac := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is larger than this tool will handle", raw)
	}
	if rupees > math.MaxInt64/1000 {
		return 0, fmt.Errorf("%q is larger than this tool will handle", raw)
	}

	paise := int64(0)
	if hasFrac {
		switch {
		case len(frac) == 0:
			// "100." — treat as whole rupees.
		case len(frac) == 1 && allDigits(frac):
			paise = int64(frac[0]-'0') * 10
		case len(frac) == 2 && allDigits(frac):
			paise = int64(frac[0]-'0')*10 + int64(frac[1]-'0')
		default:
			return 0, fmt.Errorf("%q has more than two decimal places; payroll is in paise", raw)
		}
	}

	total := rupees*100 + paise
	if negative {
		total = -total
	}
	return Paise(total), nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// BasisPoints is a rate in hundredths of a per cent: 12% is 1200, 0.75% is 75,
// 3.25% is 325, 0.5% is 50. Every statutory rate in Indian payroll falls on a
// hundredth of a per cent or coarser, so a rate is an exact integer here and
// never a float that has to be trusted.
type BasisPoints int

// Percent renders a rate the way a circular writes it: "12", "0.75", "3.25".
func (b BasisPoints) Percent() string {
	negative := b < 0
	value := int(b)
	if negative {
		value = -value
	}
	sign := ""
	if negative {
		sign = "-"
	}
	whole, frac := value/100, value%100
	if frac == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	if frac%10 == 0 {
		return fmt.Sprintf("%s%d.%d", sign, whole, frac/10)
	}
	return fmt.Sprintf("%s%d.%02d", sign, whole, frac)
}

// Apply works out rate × amount, rounded half away from zero to the nearest
// paise. Half away from zero rather than half to even because that is what a
// person checking the figure with a calculator will get.
func (b BasisPoints) Apply(amount Paise) Paise {
	product := int64(amount) * int64(b)
	if product == 0 {
		return 0
	}
	const divisor = 10000
	if product < 0 {
		return Paise(-((-product + divisor/2) / divisor))
	}
	return Paise((product + divisor/2) / divisor)
}

// Rounding says how a contribution is taken to a whole rupee. The schemes do
// not agree with each other and both have changed their instructions, so the
// mode is the employer's to set per scheme rather than this package's to
// assume.
type Rounding string

const (
	// RoundNearest takes an amount to the nearest rupee, half away from zero.
	RoundNearest Rounding = "nearest"
	// RoundUp takes any part of a rupee up to the next whole rupee.
	RoundUp Rounding = "up"
	// RoundDown drops any part of a rupee.
	RoundDown Rounding = "down"
	// RoundNone leaves the paise alone.
	RoundNone Rounding = "none"
)

// AllRoundings is every mode, for a form that offers the choice.
func AllRoundings() []Rounding { return []Rounding{RoundNearest, RoundUp, RoundDown, RoundNone} }

// Validate rejects a mode this package does not implement, so a typo in the
// config file is caught when the file loads rather than silently behaving as
// one of the modes.
func (r Rounding) Validate() error {
	for _, known := range AllRoundings() {
		if r == known {
			return nil
		}
	}
	return fmt.Errorf("%q is not a rounding mode: use nearest, up, down or none", string(r))
}

// Round takes an amount to a whole rupee in this mode.
func (r Rounding) Round(amount Paise) Paise {
	value := int64(amount)
	negative := value < 0
	if negative {
		value = -value
	}
	rupees, frac := value/100, value%100
	if frac != 0 {
		switch r {
		case RoundUp:
			rupees++
		case RoundNearest:
			if frac >= 50 {
				rupees++
			}
		case RoundDown:
			// drop the paise
		default:
			// RoundNone and anything unrecognised leave the amount alone.
			return amount
		}
	}
	out := Paise(rupees * 100)
	if negative {
		out = -out
	}
	return out
}

// Share works out rate × amount and rounds it once, to a whole rupee in this
// mode. Going by way of the nearest paisa loses the fraction that decides: 0.75
// per cent of 6,667 is 50.0025, which rounded up is 51 and not 50.
func (r Rounding) Share(rate BasisPoints, amount Paise) Paise {
	const rupee = 10000 * 100
	product := int64(rate) * int64(amount)
	switch r {
	case RoundUp:
		product += rupee - 1
	case RoundNearest:
		product += rupee / 2
	case RoundDown:
	default:
		return rate.Apply(amount)
	}
	return Paise(product / rupee * 100)
}

// Min and Max on amounts, used by the ceilings and floors the schemes impose.
func Min(a, b Paise) Paise {
	if a < b {
		return a
	}
	return b
}

// Max returns the larger of two amounts.
func Max(a, b Paise) Paise {
	if a > b {
		return a
	}
	return b
}

// Clamp holds an amount at or below a ceiling, where a zero or negative
// ceiling means there is no ceiling at all — which is how the config says
// "pay on the whole wage".
func Clamp(amount, ceiling Paise) Paise {
	if ceiling <= 0 {
		return amount
	}
	return Min(amount, ceiling)
}

// errNegative is returned wherever an amount that cannot be negative is.
var errNegative = errors.New("an amount here cannot be negative")

func nonNegative(label string, amount Paise) error {
	if amount < 0 {
		return fmt.Errorf("%s: %w", label, errNegative)
	}
	return nil
}
