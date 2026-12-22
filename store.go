package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/micro-payroll-pf-esi-pt-tds/internal/payroll"
)

// Store keeps the payroll register and the rate config in memory and on disk,
// in two plain JSON files.
//
// They are deliberately two files. The register is somebody's employees and
// what they were paid; the config is the rates, which a bookkeeper will want
// to open in an editor every April and after every circular. Keeping them
// apart means the file you edit by hand is small enough to read, and a mistake
// in it cannot take the payroll with it: a config that does not validate is
// refused at load and the previous one stays in use.
//
// Writes go to a temporary file in the same directory and are then renamed
// over the old one, so a crash, a full disk or a closed laptop leaves the
// previous good file intact rather than half of a new one.
type Store struct {
	mu sync.RWMutex

	dataPath   string
	configPath string

	register *payroll.Register
	config   payroll.Config
}

// OpenStore loads both files, writing the config out with its shipped defaults
// if there is not one yet — so that the first thing an employer can do is open
// it and check every rate against the circular, which is the whole point of
// the file.
func OpenStore(dataPath, configPath string) (*Store, error) {
	data, err := filepath.Abs(dataPath)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", dataPath, err)
	}
	conf, err := filepath.Abs(configPath)
	if err != nil {
		return nil, fmt.Errorf("config file %s: %w", configPath, err)
	}

	s := &Store{dataPath: data, configPath: conf, register: payroll.New(), config: payroll.DefaultConfig()}
	s.config.Normalise()

	raw, err := os.ReadFile(data)
	switch {
	case errors.Is(err, fs.ErrNotExist) || (err == nil && len(raw) == 0):
		// Nothing saved yet. The file is not created until something is, so
		// running the tool to look at it leaves nothing behind.
	case err != nil:
		return nil, fmt.Errorf("could not read the data file %s: %w", data, err)
	default:
		loaded := payroll.New()
		if err := json.Unmarshal(raw, loaded); err != nil {
			return nil, fmt.Errorf("the data file %s is not valid JSON: %w", data, err)
		}
		loaded.Normalise()
		s.register = loaded
	}

	rawConfig, err := os.ReadFile(conf)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := s.saveConfig(); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, fmt.Errorf("could not read the config file %s: %w", conf, err)
	case len(rawConfig) == 0:
		if err := s.saveConfig(); err != nil {
			return nil, err
		}
	default:
		var loaded payroll.Config
		if err := json.Unmarshal(rawConfig, &loaded); err != nil {
			return nil, fmt.Errorf("the config file %s is not valid JSON: %w\n\n"+
				"Nothing has been changed. Fix the file, or move it aside and the tool will write a "+
				"fresh one with the shipped rates in it", conf, err)
		}
		loaded.Normalise()
		if err := loaded.Validate(); err != nil {
			return nil, fmt.Errorf("the config file %s will not do: %w\n\n"+
				"Nothing has been changed. Rates are in hundredths of a per cent — twelve per cent "+
				"is 1200 — and amounts are in paise, so fifteen thousand rupees is 1500000", conf, err)
		}
		s.config = loaded
	}

	return s, nil
}

// DataPath and ConfigPath are shown at startup and in the interface so the
// employer always knows which files they are editing.
func (s *Store) DataPath() string { return s.dataPath }

// ConfigPath is where the rates live.
func (s *Store) ConfigPath() string { return s.configPath }

// Config returns a copy of the rates.
func (s *Store) Config() payroll.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

// Read runs fn against the register and the config under a read lock. fn must
// not keep the pointer or change anything behind it.
func (s *Store) Read(fn func(r *payroll.Register, cfg payroll.Config)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register, s.config)
}

// Write runs fn against the register under a write lock and saves the file if
// fn succeeds. Nothing is saved if fn fails, and the domain validates every
// edit before it touches a row, so a rejected edit leaves memory untouched.
func (s *Store) Write(fn func(r *payroll.Register, cfg payroll.Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.register, s.config); err != nil {
		return err
	}
	return s.save()
}

// SetConfig replaces the rates, after validating them. The register is not
// touched: a posted month keeps the figures it was posted with, so changing a
// rate in October does not rewrite what was paid in June.
func (s *Store) SetConfig(cfg payroll.Config) error {
	cfg.Normalise()
	if err := cfg.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.config = cfg
	return s.saveConfig()
}

// TakeCurrentRates replaces the figures in the saved rate file that the law has
// overtaken. The new file is saved before it is used.
func (s *Store) TakeCurrentRates() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.config.TakeCurrentRates()
	if err := writeJSONFile(s.configPath, current); err != nil {
		return err
	}
	s.config = current
	return nil
}

// ReplaceEmployees swaps the whole staff list, used by an import that replaces
// the register rather than merging into it. The establishment details and the
// posted months are kept, because a spreadsheet of employees says nothing
// about either.
func (s *Store) ReplaceEmployees(replacement []payroll.Employee) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := payroll.New()
	fresh.Establishment = s.register.Establishment
	fresh.Runs = s.register.Runs
	for _, employee := range replacement {
		if _, err := fresh.Put(s.config, employee); err != nil {
			return err
		}
	}
	fresh.Normalise()
	s.register = fresh
	return s.save()
}

func (s *Store) save() error { return writeJSONFile(s.dataPath, s.register) }

func (s *Store) saveConfig() error { return writeJSONFile(s.configPath, s.config) }

// writeJSONFile writes a file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func writeJSONFile(path string, payload any) error {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode %s: %w", filepath.Base(path), err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// These files hold somebody's staff, their pay and their account numbers.
	// They are readable by their owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("could not replace %s: %w", path, err)
	}
	return nil
}
