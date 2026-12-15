// Command micro-payroll-pf-esi-pt-tds runs a statutory Indian payroll for a
// shop with a handful of staff: provident fund, pension and deposit-linked
// insurance; state insurance; the state's professional tax; and tax deducted
// at source from salary under section 192. It produces payslips, the
// Electronic Challan-cum-Return input file for the provident fund, and the
// remittance figures for every scheme.
//
// Not one rate, wage ceiling, threshold or slab is a constant in this
// programme. They all live in a JSON config file the employer owns and edits,
// each labelled with the instrument it came from and with an instruction to
// check it against the current circular. The tool ships no state's
// professional tax schedule at all, because professional tax is a state levy
// and there is no national table to ship.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in two plain JSON files on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no link to any
// government portal. It files nothing on anybody's behalf.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./micro-payroll-data.json", "path to the local payroll data file")
	config := flag.String("config", "./micro-payroll-config.json", "path to the rate config file; written with the shipped defaults if it does not exist")
	flag.Parse()

	if err := run(*addr, *data, *config); err != nil {
		log.Fatalf("micro-payroll: %v", err)
	}
}

func run(addr, data, config string) error {
	store, err := OpenStore(data, config)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Micro payroll — provident fund, state insurance, professional tax, tax at source")
	out.Printf("  open        http://%s", listener.Addr().String())
	out.Printf("  payroll     %s", store.DataPath())
	out.Printf("  rates       %s", store.ConfigPath())
	out.Printf("  check them  every rate, ceiling and slab is in the rate file — verify against the current circular")
	out.Printf("  offline     nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
