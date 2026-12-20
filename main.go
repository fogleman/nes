package main

import (
	"log"
	"os"

	"github.com/fogleman/nes/ui"
)

func main() {
	log.SetFlags(0)
	paths, dir := getPaths()
	if len(paths) == 0 {
		log.Fatalln("no rom files specified or found")
	}
	ui.Run(paths, dir)
}

// getPaths returns the ROMs to offer: those in the directory given (or
// the working directory), along with that directory so the list can be
// refreshed, or the single file given.
func getPaths() ([]string, string) {
	var arg string
	args := os.Args[1:]
	if len(args) == 1 {
		arg = args[0]
	} else {
		arg, _ = os.Getwd()
	}
	info, err := os.Stat(arg)
	if err != nil {
		return nil, ""
	}
	if info.IsDir() {
		return ui.ScanROMs(arg), arg
	}
	return []string{arg}, ""
}
