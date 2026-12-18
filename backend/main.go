package main

import (
	"flag"
	"log"
)

func main() {
	exportDir := flag.String("export", "", "Export read-only API responses for GitHub Pages")
	flag.Parse()

	if *exportDir != "" {
		if err := ExportPages(*exportDir); err != nil {
			log.Fatal(err)
		}
		return
	}

	Run()
}
