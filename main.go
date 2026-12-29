// Command contactless-guest-check-digital-guest keeps a small hotel's guest
// register as a searchable, tamper-evident, append-only record instead of an
// illegible paper book. A guest can self-fill a registration card from a QR
// link; the desk verifies it; the register answers the two questions an
// inspector asks — who was here on a day, and where is a named guest — and
// flags foreign and OCI-cardholder guests whose arrival and departure must be
// reported to the government on Form III within 24 hours.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and keeps everything in
// one plain JSON file on the same machine. It makes no outbound network
// connection of any kind: there is no telemetry, no update check, and no
// connection to any government portal. Form III is filed by the operator on the
// portal; this tool only prepares the details and records the reference.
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
	data := flag.String("data", "./contactless-guest-check-digital-guest-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("contactless-guest-check-digital-guest: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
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
	out.Printf("Contactless guest check-in & digital guest register")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; Form III is filed by you on the portal; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
