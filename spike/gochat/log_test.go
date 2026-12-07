package main

import (
	"io"
	"log"
	"os"
)

func captureLog(w io.Writer) func() {
	log.SetOutput(io.MultiWriter(w, os.Stderr))
	return func() { log.SetOutput(os.Stderr) }
}
