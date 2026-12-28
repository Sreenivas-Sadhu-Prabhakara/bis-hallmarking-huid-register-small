// Command bis-hallmarking-huid-register-small is a per-piece hallmarking
// register for a small gold jeweller: each article with its grade, weight and
// photo, the lots sent to an Assaying & Hallmarking Centre, the HUIDs that
// came back, a per-piece answer to "may this be sold unhallmarked?" from the
// rules and the shop's own answers, and the purity disclosure the bill must
// carry at the point of sale.
//
// One binary, standard library only. It serves a small web interface on the
// loopback address and keeps everything in one JSON file on this machine. It
// makes no outbound network connection: it does not talk to BIS, Manak Online
// or anything else.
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
	data := flag.String("data", "./bis-hallmarking-huid-register-small-data.json", "path to the local data file")
	flag.Parse()
	if err := run(*addr, *data); err != nil {
		log.Fatalf("bis-hallmarking-huid-register-small: %v", err)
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
	out.Printf("BIS hallmarking (HUID) register")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	if store.chain != nil {
		out.Printf("  WARNING   the register's chain is broken at entry #%d: %s", store.chain.Seq, store.chain.Why)
	}
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
