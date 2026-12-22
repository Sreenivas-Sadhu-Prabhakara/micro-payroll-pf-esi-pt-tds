package payroll

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestShippedConfigValidatesAndCarriesItsSources(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Normalise()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the shipped config does not validate: %v", err)
	}
	for label, source := range map[string]string{
		"provident fund":   cfg.EPF.Source,
		"state insurance":  cfg.ESI.Source,
		"professional tax": cfg.PT.Source,
		"tax at source":    cfg.TDS.Source,
	} {
		if strings.TrimSpace(source) == "" {
			t.Errorf("%s carries no source", label)
		}
	}
	for label, verify := range map[string]string{
		"provident fund":   cfg.EPF.Verify,
		"state insurance":  cfg.ESI.Verify,
		"professional tax": cfg.PT.Verify,
		"tax at source":    cfg.TDS.Verify,
		"the limits":       cfg.TDS.Limits.Verify,
	} {
		if verify != VerifyNotice {
			t.Errorf("%s says %q rather than the verify notice", label, verify)
		}
	}
	for key, regime := range cfg.TDS.Regimes {
		if regime.Verify != VerifyNotice || strings.TrimSpace(regime.Source) == "" {
			t.Errorf("regime %q has no source or no verify notice", key)
		}
	}
}

// The tool ships no state's professional tax schedule and no surcharge
// schedule, on purpose. If either ever appears, it has to be because somebody
// put a real notified schedule in — not because a figure was recalled.
func TestNoStateScheduleOrSurchargeIsAsserted(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.PT.StateKey != "" {
		t.Errorf("a professional tax schedule is selected out of the box: %q", cfg.PT.StateKey)
	}
	if _, ok := cfg.SelectedPTSchedule(); ok {
		t.Error("a state schedule resolves out of the box")
	}
	for key, schedule := range cfg.PT.Schedules {
		if !strings.Contains(strings.ToUpper(schedule.Label), "EXAMPLE") {
			t.Errorf("the shipped schedule %q is not marked as an example: %q", key, schedule.Label)
		}
		if !strings.Contains(strings.ToUpper(schedule.Source), "EXAMPLE") {
			t.Errorf("the shipped schedule %q claims a source: %q", key, schedule.Source)
		}
	}
	for key, regime := range cfg.TDS.Regimes {
		if len(regime.Surcharge) != 0 {
			t.Errorf("regime %q ships a surcharge schedule", key)
		}
	}
	if cfg.TDS.SurchargeWarnAbove <= 0 {
		t.Error("no surcharge warning threshold is set, so a high earner would be silently short")
	}
}

func TestConfigRejectsARateTypedAsAPercentage(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EPF.EmployeeRateBP = 12 * 10000 // 12 written as 120000 basis points
	err := cfg.Validate()
	if err == nil {
		t.Fatal("a rate of 1,200 per cent was accepted")
	}
	if !strings.Contains(err.Error(), "1200") {
		t.Errorf("the message does not explain the basis point convention: %v", err)
	}
}

func TestConfigRejectsAPensionShareBiggerThanTheEmployerShare(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EPF.PensionRateBP = 1500
	if err := cfg.Validate(); err == nil {
		t.Fatal("a pension share above the whole employer contribution was accepted")
	}
}

func TestConfigRejectsBrokenSlabs(t *testing.T) {
	cases := map[string]func(*Config){
		"a closed top slab": func(c *Config) {
			regime := c.TDS.Regimes["old"]
			regime.Slabs[len(regime.Slabs)-1].UpTo = Rupees(2000000)
			c.TDS.Regimes["old"] = regime
		},
		"an open slab in the middle": func(c *Config) {
			regime := c.TDS.Regimes["old"]
			regime.Slabs = []TaxSlab{{UpTo: 0, RateBP: 500}, {UpTo: Rupees(500000), RateBP: 2000}}
			c.TDS.Regimes["old"] = regime
		},
		"no slabs at all": func(c *Config) {
			regime := c.TDS.Regimes["old"]
			regime.Slabs = nil
			c.TDS.Regimes["old"] = regime
		},
		"a default regime that is not in the file": func(c *Config) {
			c.TDS.DefaultRegime = "nonesuch"
		},
		"a selected schedule that is not in the file": func(c *Config) {
			c.PT.StateKey = "nonesuch"
		},
		"a professional tax band with a closed top": func(c *Config) {
			c.PT.Schedules["broken"] = PTSchedule{
				Label: "broken", Slabs: []PTSlab{{UpTo: Rupees(10000), Amount: Rupees(100)}},
			}
			c.PT.StateKey = "broken"
		},
		"an adjustment month that is not a month": func(c *Config) {
			c.PT.Schedules["broken"] = PTSchedule{
				Label: "broken", AdjustMonth: 13,
				Slabs: []PTSlab{{UpTo: 0, Amount: Rupees(100)}},
			}
		},
		"a rounding mode nobody implements": func(c *Config) {
			c.ESI.Rounding = "sideways"
		},
	}
	for name, breakIt := range cases {
		cfg := DefaultConfig()
		cfg.Normalise()
		breakIt(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestNormaliseSortsSlabsAndFillsBlanks(t *testing.T) {
	cfg := Config{
		TDS: TDSConfig{
			Regimes: map[string]Regime{
				"muddled": {
					Slabs: []TaxSlab{
						{UpTo: 0, RateBP: 3000},
						{UpTo: Rupees(500000), RateBP: 500},
						{UpTo: Rupees(250000), RateBP: 0},
					},
				},
			},
		},
		PT: PTConfig{
			Schedules: map[string]PTSchedule{
				"muddled": {Slabs: []PTSlab{{UpTo: 0, Amount: Rupees(200)}, {UpTo: Rupees(15000), Amount: 0}}},
			},
		},
	}
	cfg.Normalise()

	slabs := cfg.TDS.Regimes["muddled"].Slabs
	if slabs[0].UpTo != Rupees(250000) || slabs[2].UpTo != 0 {
		t.Errorf("the slabs were not put in order: %+v", slabs)
	}
	bands := cfg.PT.Schedules["muddled"].Slabs
	if bands[0].UpTo != Rupees(15000) || bands[1].UpTo != 0 {
		t.Errorf("the bands were not put in order: %+v", bands)
	}
	if cfg.TDS.Regimes["muddled"].Verify != VerifyNotice {
		t.Error("the verify notice was not filled in")
	}
	if cfg.TDS.Regimes["muddled"].Label != "muddled" {
		t.Error("a regime with no label did not fall back to its key")
	}
	if cfg.EPF.Rounding == "" || cfg.ESI.Rounding == "" || cfg.TDS.Rounding == "" {
		t.Error("a rounding mode was left empty")
	}
	if cfg.Notice == "" || cfg.Version == 0 {
		t.Error("the notice or the version was left empty")
	}
}

func TestConfigSurvivesAJSONRoundTrip(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Normalise()
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("encoding: %v", err)
	}
	var back Config
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("decoding: %v", err)
	}
	back.Normalise()
	if err := back.Validate(); err != nil {
		t.Fatalf("the config does not validate after a round trip: %v", err)
	}
	if !reflect.DeepEqual(back.EPF, cfg.EPF) || back.ESI != cfg.ESI {
		t.Error("the provident fund or insurance block changed in the round trip")
	}
	if len(back.TDS.Regimes) != len(cfg.TDS.Regimes) || len(back.PT.Schedules) != len(cfg.PT.Schedules) {
		t.Error("a regime or a schedule was lost in the round trip")
	}
	// The amounts have to survive as paise, not as a float that nearly works.
	if back.EPF.WageCeiling != Rupees(15000) || back.EPF.CeilingsFrom[0].WageCeiling != Rupees(25000) {
		t.Errorf("the wage ceilings came back as %s and %+v", back.EPF.WageCeiling, back.EPF.CeilingsFrom)
	}
}

func TestEmployeeValidation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Normalise()
	good := member("OK", Rupees(20000), 0, 0, 0)
	good.PAN = "ABCDE1234F"
	good.UAN = "100000000010"
	if err := good.Validate(cfg); err != nil {
		t.Fatalf("a good record was rejected: %v", err)
	}

	cases := map[string]func(*Employee){
		"no code":                 func(e *Employee) { e.Code = "" },
		"a code with a space":     func(e *Employee) { e.Code = "A B" },
		"no name":                 func(e *Employee) { e.Name = "" },
		"a short PAN":             func(e *Employee) { e.PAN = "ABCDE123" },
		"a PAN with digits first": func(e *Employee) { e.PAN = "12345ABCDE" },
		"an eleven digit UAN":     func(e *Employee) { e.UAN = "10000000001" },
		"a letter in the UAN":     func(e *Employee) { e.UAN = "10000000001X" },
		"no pay at all":           func(e *Employee) { e.Pay = Pay{} },
		"negative pay":            func(e *Employee) { e.Pay.Basic = Rupees(-100) },
		"leaving before joining": func(e *Employee) {
			e.JoinedOn = NewDate(2026, time.April, 1)
			e.LeftOn = NewDate(2026, time.March, 1)
		},
		"a pension member outside the fund":         func(e *Employee) { e.EPFMember = false },
		"a regime that is not in the file":          func(e *Employee) { e.Declarations.Regime = "nonesuch" },
		"a schedule that is not in the file":        func(e *Employee) { e.PTScheduleKey = "nonesuch" },
		"a voluntary rate above a hundred per cent": func(e *Employee) { e.VoluntaryPFRateBP = 20000 },
	}
	for name, breakIt := range cases {
		e := good
		breakIt(&e)
		e.Normalise()
		if err := e.Validate(cfg); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestEstablishmentValidationChecksTheTAN(t *testing.T) {
	good := Establishment{TAN: "BLRT12345E", PAN: "AABCT1234H"}
	if err := good.Validate(); err != nil {
		t.Fatalf("a good establishment was rejected: %v", err)
	}
	for _, bad := range []string{"BLRT1234E", "BLR123456E", "BLRT123456", "1LRT12345E"} {
		e := Establishment{TAN: bad}
		if err := e.Validate(); err == nil {
			t.Errorf("the TAN %q was accepted", bad)
		}
	}
}

func TestPayableDays(t *testing.T) {
	e := member("D", Rupees(30000), 0, 0, 0)
	april := NewMonth(2026, time.April)
	if got := e.PayableDaysIn(april); got != 30 {
		t.Errorf("a full month gave %d days", got)
	}
	e.JoinedOn = NewDate(2026, time.April, 16)
	if got := e.PayableDaysIn(april); got != 15 {
		t.Errorf("joining on the sixteenth gave %d days, want 15", got)
	}
	e.LeftOn = NewDate(2026, time.April, 20)
	if got := e.PayableDaysIn(april); got != 5 {
		t.Errorf("joining on the sixteenth and leaving on the twentieth gave %d days, want 5", got)
	}
	e = member("D", Rupees(30000), 0, 0, 0)
	e.LeftOn = NewDate(2026, time.March, 31)
	if e.OnPayrollIn(april) || e.PayableDaysIn(april) != 0 {
		t.Error("somebody who left in March was on April's payroll")
	}
}
