package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/httpdrive"
)

// driveHTTP serves the wire protocol over stdio for a project whose bindings
// declare http forms (R13 d1). A project whose bindings do not parse, or that
// declares no [http], is refused before any request is read: a driver with
// nothing to send would answer every request with a fault, which reads as the
// system failing rather than as the project being incomplete.
func driveHTTP(dir string, in io.Reader, out io.Writer) error {
	rep, err := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
	if err != nil {
		return err
	}
	if !rep.OK() {
		return fmt.Errorf("the bindings are refused: %v", rep.Refusals)
	}
	if rep.Bindings.HTTP == nil {
		return fmt.Errorf("%s declares no [http], so there is nothing for this driver to send", filepath.Join(dir, "bindings.toml"))
	}
	d := httpdrive.New(rep.Bindings, os.Getenv(rep.Bindings.HTTP.BaseEnv))
	// A SIGNAL CLEANS UP TOO (rook, coop r13.1/23): the system this driver may
	// have started is killed by process group and its state removed on SIGTERM
	// or SIGINT, as on a clean end -- and a SIGKILL is covered by the
	// parent-death signal the child was started with.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		s := <-sig
		d.Close()
		fmt.Fprintf(os.Stderr, "drive http: stopped by %v; the system it started is stopped and its state removed\n", s)
		os.Exit(1)
	}()
	return d.Run(in, out)
}
