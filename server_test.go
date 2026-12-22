package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/micro-payroll-pf-esi-pt-tds/internal/payroll"
)

func testServer(t *testing.T) (*Server, *Store, string) {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "payroll-data.json")
	config := filepath.Join(dir, "payroll-config.json")
	store, err := OpenStore(data, config)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html><title>payroll</title>")}}
	return NewServer(store, ui), store, dir
}

func do(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encoding the request: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding the response (%d): %v\n%s", rec.Code, err, rec.Body.String())
	}
	return out
}

func TestConfigFileIsWrittenOnFirstRun(t *testing.T) {
	_, store, dir := testServer(t)
	raw, err := os.ReadFile(filepath.Join(dir, "payroll-config.json"))
	if err != nil {
		t.Fatalf("the config file was not written: %v", err)
	}
	if !bytes.Contains(raw, []byte(payroll.VerifyNotice)) {
		t.Error("the config file does not carry the verify notice")
	}
	if !bytes.Contains(raw, []byte("Code on Social Security, 2020")) {
		t.Error("the config file does not name the social security law")
	}
	// The payroll file is not created until something is saved.
	if _, err := os.Stat(store.DataPath()); !os.IsNotExist(err) {
		t.Error("an empty payroll file was created before anything was saved")
	}
}

func TestStateCarriesTheRatesAndTheFilePaths(t *testing.T) {
	s, store, _ := testServer(t)
	rec := do(t, s, "GET", "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d: %s", rec.Code, rec.Body.String())
	}
	out := decode[stateResponse](t, rec)
	if out.ConfigFile != store.ConfigPath() || out.DataFile != store.DataPath() {
		t.Error("the file paths are not in the state")
	}
	if out.Config.EPF.EmployeeRateBP != 1200 {
		t.Errorf("the employee rate in the state = %d", out.Config.EPF.EmployeeRateBP)
	}
	if out.VerifyNotice != payroll.VerifyNotice {
		t.Error("the verify notice is not in the state")
	}
	if len(out.ECRHeader) != 11 {
		t.Errorf("the return file header has %d fields", len(out.ECRHeader))
	}
	if out.Config.PT.StateKey != "" {
		t.Errorf("a professional tax schedule is selected out of the box: %q", out.Config.PT.StateKey)
	}
}

func TestAWholeMonthOverTheAPI(t *testing.T) {
	s, _, _ := testServer(t)

	establishment := payroll.Establishment{
		Name: "Test Works", PFCode: "KN/BNG/0000000/000", ESICCode: "00000000000000000",
		TAN: "BLRT12345E", PAN: "AABCT1234H", State: "Karnataka",
	}
	if rec := do(t, s, "PUT", "/api/establishment", establishment); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/establishment = %d: %s", rec.Code, rec.Body.String())
	}

	employee := payroll.Employee{
		Code: "RAJ", Name: "Rajesh", PAN: "ABCDE1234F", UAN: "100000000001", ESICNumber: "1234567890",
		Pay:       payroll.Pay{Basic: payroll.Rupees(12000), HouseRentAllowance: payroll.Rupees(5000)},
		EPFMember: true, EPSMember: true,
	}
	if rec := do(t, s, "PUT", "/api/employee", employee); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/employee = %d: %s", rec.Code, rec.Body.String())
	}

	// Two days of loss of pay, saved as a draft.
	inputs := inputsRequest{
		Month:  payroll.NewMonth(2026, 4),
		Inputs: []payroll.MonthlyInput{{Code: "RAJ", LOPDays: 2}},
	}
	rec := do(t, s, "PUT", "/api/inputs", inputs)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/inputs = %d: %s", rec.Code, rec.Body.String())
	}
	run := decode[runResponse](t, rec)
	if len(run.Lines) != 1 {
		t.Fatalf("%d payslips in the preview", len(run.Lines))
	}
	if run.Lines[0].LOPDays != 2 || run.Lines[0].PaidDays != 28 {
		t.Errorf("the draft did not reach the run: %d days of loss of pay, %d paid",
			run.Lines[0].LOPDays, run.Lines[0].PaidDays)
	}
	if run.Posted {
		t.Error("a preview came back marked as posted")
	}
	if run.Challan.EPFTotal == 0 {
		t.Error("the remittance sheet is empty")
	}
	if len(run.ECR) != 1 {
		t.Errorf("the return file preview has %d lines", len(run.ECR))
	}

	// The draft survives a reload of the run.
	rec = do(t, s, "GET", "/api/run?month=2026-04", nil)
	again := decode[runResponse](t, rec)
	if len(again.Inputs) != 1 || again.Inputs[0].LOPDays != 2 {
		t.Errorf("the draft was not saved: %+v", again.Inputs)
	}

	// Post it.
	rec = do(t, s, "POST", "/api/post", inputsRequest{Month: payroll.NewMonth(2026, 4)})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/post = %d: %s", rec.Code, rec.Body.String())
	}
	posted := decode[runResponse](t, rec)
	if !posted.Posted {
		t.Error("the posted month did not come back marked as posted")
	}
	if posted.Lines[0].NetPay != run.Lines[0].NetPay {
		t.Errorf("posting changed the net pay from %s to %s",
			run.Lines[0].NetPay, posted.Lines[0].NetPay)
	}

	// Posting it twice is refused.
	if rec := do(t, s, "POST", "/api/post", inputsRequest{Month: payroll.NewMonth(2026, 4)}); rec.Code == http.StatusOK {
		t.Error("April was posted twice")
	}

	// The return file downloads with the separator the organisation expects.
	rec = do(t, s, "GET", "/api/ecr?month=2026-04", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/ecr = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), payroll.ECRSeparator) {
		t.Errorf("the return file has no separator in it: %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "ecr-2026-04.txt") {
		t.Errorf("the download is named %q", got)
	}

	// And the payroll sheet.
	rec = do(t, s, "GET", "/api/payroll.csv?month=2026-04", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "month,code,name") {
		t.Errorf("the payroll sheet came back as %d: %q", rec.Code, firstLine(rec.Body.String()))
	}

	// An employee with a posted payslip cannot be deleted.
	if rec := do(t, s, "DELETE", "/api/employee?code=RAJ", nil); rec.Code != http.StatusConflict {
		t.Errorf("deleting an employee with a posted payslip gave %d, want 409", rec.Code)
	}

	// Unposting lets the month be run again.
	if rec := do(t, s, "POST", "/api/unpost", inputsRequest{Month: payroll.NewMonth(2026, 4)}); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/unpost = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, s, "DELETE", "/api/employee?code=RAJ", nil); rec.Code != http.StatusOK {
		t.Errorf("deleting after unposting gave %d: %s", rec.Code, rec.Body.String())
	}
}

func TestABadConfigIsRefusedAndTheOldOneStays(t *testing.T) {
	s, store, _ := testServer(t)
	before := store.Config()

	broken := before
	broken.EPF.EmployeeRateBP = 120000 // twelve per cent written as a percentage of a percentage
	rec := do(t, s, "PUT", "/api/config", broken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a rate of 1,200 per cent was accepted: %d", rec.Code)
	}
	if store.Config().EPF.EmployeeRateBP != before.EPF.EmployeeRateBP {
		t.Error("the refused config was saved anyway")
	}

	good := before
	good.PT.StateKey = "example-flat"
	good.ESI.WageCeiling = payroll.Rupees(25000)
	if rec := do(t, s, "PUT", "/api/config", good); rec.Code != http.StatusOK {
		t.Fatalf("a good config was refused: %d %s", rec.Code, rec.Body.String())
	}
	if store.Config().ESI.WageCeiling != payroll.Rupees(25000) {
		t.Error("the new ceiling was not saved")
	}

	// And it survives a reload from disk.
	reopened, err := OpenStore(store.DataPath(), store.ConfigPath())
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	if reopened.Config().ESI.WageCeiling != payroll.Rupees(25000) ||
		reopened.Config().PT.StateKey != "example-flat" {
		t.Error("the saved config did not come back from disk")
	}
}

func TestAnUnreadableConfigIsRefusedAtStartup(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config.json")
	if err := os.WriteFile(config, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(filepath.Join(dir, "data.json"), config); err == nil {
		t.Fatal("a config file that is not JSON was accepted")
	}

	if err := os.WriteFile(config, []byte(`{"epf":{"employeeRateBP":999999}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := OpenStore(filepath.Join(dir, "data.json"), config)
	if err == nil {
		t.Fatal("a config file with an impossible rate was accepted")
	}
	if !strings.Contains(err.Error(), "hundredths of a per cent") {
		t.Errorf("the error does not explain the convention: %v", err)
	}
}

func TestEmployeeImportOverTheAPI(t *testing.T) {
	s, _, _ := testServer(t)
	sheet := "code,name,basic,epf_member,eps_member\nAAA,First,20000,yes,yes\nBBB,Second,15000,yes,yes\n"
	req := httptest.NewRequest("POST", "/api/employees.csv?mode=replace", strings.NewReader(sheet))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("importing = %d: %s", rec.Code, rec.Body.String())
	}
	out := decode[importResponse](t, rec)
	if out.Employees != 2 || len(out.Warnings) != 0 {
		t.Errorf("%d employees, warnings %v", out.Employees, out.Warnings)
	}

	rec = do(t, s, "GET", "/api/employees.csv", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "AAA") {
		t.Errorf("the export came back as %d: %q", rec.Code, firstLine(rec.Body.String()))
	}
}

func TestUnknownFieldsAreRefusedRatherThanIgnored(t *testing.T) {
	s, _, _ := testServer(t)
	req := httptest.NewRequest("PUT", "/api/employee",
		strings.NewReader(`{"code":"X","name":"X","pay":{"basic":100000},"epfMember":true,"nonsense":1}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("a body with an unknown field gave %d, want 400 — a silently ignored field is a "+
			"silently wrong payslip", rec.Code)
	}
}

func TestSecurityHeadersAreSet(t *testing.T) {
	s, _, _ := testServer(t)
	rec := do(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// A rate file saved before the ceiling rose is named as out of date, stays as it
// is until the employer asks, and is put right by one request that is kept.
func TestTakingTheCurrentRatesOverTheAPI(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "rates.json")
	raw, err := os.ReadFile("testdata/rates-before-law-update.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(dir, "data.json"), config)
	if err != nil {
		t.Fatalf("the old rate file does not open: %v", err)
	}
	s := NewServer(store, fstest.MapFS{})
	if out := decode[stateResponse](t, do(t, s, "GET", "/api/state", nil)); len(out.Outdated) != 3 ||
		out.Config.EPF.WageCeiling != payroll.Rupees(15000) || len(out.Config.EPF.CeilingsFrom) != 0 {
		t.Errorf("the old file was changed or not named: %+v", out.Outdated)
	}
	if after, _ := os.ReadFile(config); !bytes.Equal(after, raw) {
		t.Error("opening the old file rewrote it")
	}
	if rec := do(t, s, "POST", "/api/config/current", nil); rec.Code != http.StatusOK {
		t.Fatalf("taking the current rates = %d: %s", rec.Code, rec.Body.String())
	}
	reopened, err := OpenStore(store.DataPath(), config)
	if err != nil {
		t.Fatal(err)
	}
	if left := reopened.Config().Outdated(); len(left) != 0 {
		t.Errorf("still out of date after a restart: %+v", left)
	}
}
