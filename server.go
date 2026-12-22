package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/micro-payroll-pf-esi-pt-tds/internal/payroll"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large, and a spreadsheet of a few hundred employees is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's payroll.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/run", s.handleRun)
	s.mux.HandleFunc("GET /api/challan", s.handleChallan)
	s.mux.HandleFunc("GET /api/ecr", s.handleECR)
	s.mux.HandleFunc("GET /api/payroll.csv", s.handlePayrollCSV)
	s.mux.HandleFunc("GET /api/employees.csv", s.handleExportEmployees)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)

	s.mux.HandleFunc("PUT /api/employee", s.handlePutEmployee)
	s.mux.HandleFunc("DELETE /api/employee", s.handleDeleteEmployee)
	s.mux.HandleFunc("PUT /api/establishment", s.handlePutEstablishment)
	s.mux.HandleFunc("PUT /api/config", s.handlePutConfig)
	s.mux.HandleFunc("POST /api/config/current", s.handleTakeCurrentRates)
	s.mux.HandleFunc("PUT /api/inputs", s.handlePutInputs)
	s.mux.HandleFunc("POST /api/post", s.handlePost)
	s.mux.HandleFunc("POST /api/unpost", s.handleUnpost)
	s.mux.HandleFunc("POST /api/employees.csv", s.handleImportEmployees)
}

// ---------- reads ----------

type stateResponse struct {
	Today      payroll.Date  `json:"today"`
	ThisMonth  payroll.Month `json:"thisMonth"`
	NextMonth  payroll.Month `json:"nextMonth"`
	DataFile   string        `json:"dataFile"`
	ConfigFile string        `json:"configFile"`

	Establishment payroll.Establishment `json:"establishment"`
	Employees     []payroll.Employee    `json:"employees"`
	PostedMonths  []payroll.Month       `json:"postedMonths"`

	Config payroll.Config `json:"config"`

	// Outdated is what the saved rate file still has from before a change in the
	// law, and OutdatedPosts the posted months that were worked out on it.
	Outdated      []payroll.OutdatedRate `json:"outdated"`
	OutdatedPosts []payroll.OutdatedPost `json:"outdatedPosts"`
	// Wages is each employee's ordinary monthly wages for the provident fund
	// and state insurance, by code, in the next month to be run.
	Wages map[string]payroll.Paise `json:"wages"`

	PTScheduleKeys []string `json:"ptScheduleKeys"`
	RegimeKeys     []string `json:"regimeKeys"`
	Roundings      []string `json:"roundings"`
	ECRHeader      []string `json:"ecrHeader"`
	VerifyNotice   string   `json:"verifyNotice"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:        payroll.Today(),
		ThisMonth:    payroll.ThisMonth(),
		DataFile:     s.store.DataPath(),
		ConfigFile:   s.store.ConfigPath(),
		Employees:    []payroll.Employee{},
		PostedMonths: []payroll.Month{},
		Roundings:    []string{},
		ECRHeader:    payroll.ECRHeader(),
		VerifyNotice: payroll.VerifyNotice,
	}
	for _, mode := range payroll.AllRoundings() {
		out.Roundings = append(out.Roundings, string(mode))
	}
	s.store.Read(func(register *payroll.Register, cfg payroll.Config) {
		out.Establishment = register.Establishment
		out.Employees = append(out.Employees, register.Employees...)
		out.PostedMonths = append(out.PostedMonths, register.PostedMonths()...)
		out.NextMonth = register.NextMonth()
		out.Config = cfg
		out.Outdated = cfg.Outdated()
		out.OutdatedPosts = register.OutdatedPosts(cfg)
		out.Wages = map[string]payroll.Paise{}
		for _, employee := range register.Employees {
			out.Wages[employee.Code] = employee.Pay.StatutoryWages(out.NextMonth)
		}
		out.PTScheduleKeys = cfg.PTScheduleKeys()
		out.RegimeKeys = cfg.RegimeKeys()
	})
	writeJSON(w, http.StatusOK, out)
}

type runResponse struct {
	payroll.RunResult
	Inputs  []payroll.MonthlyInput `json:"inputs"`
	Challan payroll.Challan        `json:"challan"`
	ECR     [][]string             `json:"ecr"`
	Law     payroll.TaxLaw         `json:"law"`
}

// month reads the payroll month from the query, defaulting to the month the
// employer is most likely to want: the one after the last posted.
func (s *Server) month(r *http.Request) (payroll.Month, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("month"))
	if raw == "" {
		var next payroll.Month
		s.store.Read(func(register *payroll.Register, _ payroll.Config) { next = register.NextMonth() })
		return next, nil
	}
	return payroll.ParseMonth(raw)
}

// runFor computes a month, or returns it as it was posted. A posted month is
// never recomputed: the payslips in it are the ones that were issued.
func (s *Server) runFor(m payroll.Month) (payroll.RunResult, []payroll.MonthlyInput, payroll.Config, error) {
	var (
		result payroll.RunResult
		inputs []payroll.MonthlyInput
		config payroll.Config
		err    error
	)
	s.store.Read(func(register *payroll.Register, cfg payroll.Config) {
		config = cfg
		inputs = register.InputsFor(m)
		if posted, ok := register.PostedRunFor(m); ok {
			result = posted.Result
			return
		}
		result, err = register.Compute(cfg, m, inputs)
	})
	if inputs == nil {
		inputs = []payroll.MonthlyInput{}
	}
	return result, inputs, config, err
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	month, err := s.month(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, inputs, cfg, err := s.runFor(month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, runResponse{
		RunResult: result,
		Inputs:    inputs,
		Challan:   payroll.BuildChallan(cfg, result),
		ECR:       payroll.ECRPreview(result),
		Law:       payroll.TaxLawFor(month),
	})
}

func (s *Server) handleChallan(w http.ResponseWriter, r *http.Request) {
	month, err := s.month(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, _, cfg, err := s.runFor(month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, payroll.BuildChallan(cfg, result))
}

func (s *Server) handleECR(w http.ResponseWriter, r *http.Request) {
	month, err := s.month(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, _, _, err := s.runFor(month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ecr-%s.txt"`, month))
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file and the employer simply downloads it again.
	_ = payroll.WriteECR(w, result)
}

func (s *Server) handlePayrollCSV(w http.ResponseWriter, r *http.Request) {
	month, err := s.month(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, _, _, err := s.runFor(month)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payroll-%s.csv"`, month))
	_ = payroll.WritePayrollCSV(w, result)
}

func (s *Server) handleExportEmployees(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="payroll-employees.csv"`)
	s.store.Read(func(register *payroll.Register, _ payroll.Config) {
		_ = payroll.WriteEmployeesCSV(w, register)
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Config())
}

// ---------- writes ----------

func (s *Server) handlePutEmployee(w http.ResponseWriter, r *http.Request) {
	var in payroll.Employee
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved payroll.Employee
	if err := s.store.Write(func(register *payroll.Register, cfg payroll.Config) error {
		var err error
		saved, err = register.Put(cfg, in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteEmployee(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which employee? give a code"))
		return
	}
	if err := s.store.Write(func(register *payroll.Register, _ payroll.Config) error {
		return register.Remove(code)
	}); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": strings.ToUpper(code)})
}

func (s *Server) handlePutEstablishment(w http.ResponseWriter, r *http.Request) {
	var in payroll.Establishment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Normalise()
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *payroll.Register, _ payroll.Config) error {
		register.Establishment = in
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (s *Server) handlePutConfig(w http.ResponseWriter, r *http.Request) {
	var in payroll.Config
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.SetConfig(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, s.store.Config())
}

// handleTakeCurrentRates puts right what the state calls outdated, and nothing
// else. It runs only when the employer asks for it.
func (s *Server) handleTakeCurrentRates(w http.ResponseWriter, r *http.Request) {
	if err := s.store.TakeCurrentRates(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, s.store.Config())
}

type inputsRequest struct {
	Month  payroll.Month          `json:"month"`
	Inputs []payroll.MonthlyInput `json:"inputs"`
}

func (s *Server) handlePutInputs(w http.ResponseWriter, r *http.Request) {
	var in inputsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *payroll.Register, _ payroll.Config) error {
		return register.SetDraft(in.Month, in.Inputs)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeRun(w, in.Month)
}

func (s *Server) handlePost(w http.ResponseWriter, r *http.Request) {
	var in inputsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *payroll.Register, cfg payroll.Config) error {
		if in.Inputs != nil {
			if err := register.SetDraft(in.Month, in.Inputs); err != nil {
				return err
			}
		}
		_, err := register.Post(cfg, in.Month, nil, payroll.Today())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeRun(w, in.Month)
}

func (s *Server) handleUnpost(w http.ResponseWriter, r *http.Request) {
	var in inputsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var removed []payroll.Month
	if err := s.store.Write(func(register *payroll.Register, _ payroll.Config) error {
		var err error
		removed, err = register.Unpost(in.Month)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

type importResponse struct {
	Mode      string   `json:"mode"`
	Employees int      `json:"employees"`
	Warnings  []string `json:"warnings"`
}

func (s *Server) handleImportEmployees(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := payroll.ReadEmployeesCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		if err := s.store.ReplaceEmployees(imported); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	case "merge":
		if err := s.store.Write(func(register *payroll.Register, cfg payroll.Config) error {
			for _, employee := range imported {
				if _, err := register.Put(cfg, employee); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
				}
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}

	s.store.Read(func(register *payroll.Register, _ payroll.Config) {
		out.Employees = len(register.Employees)
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

func (s *Server) writeRun(w http.ResponseWriter, m payroll.Month) {
	result, inputs, cfg, err := s.runFor(m)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, runResponse{
		RunResult: result,
		Inputs:    inputs,
		Challan:   payroll.BuildChallan(cfg, result),
		ECR:       payroll.ECRPreview(result),
		Law:       payroll.TaxLawFor(m),
	})
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
