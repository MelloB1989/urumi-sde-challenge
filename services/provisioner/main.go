package main

import (
	"log"
	"os"
	"provisioner/cmd"
)

func main() {
	mode := "api"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	switch mode {
	case "api":
		cmd.StartAPIServer()
	case "worker":
		cmd.StartProvisionerWorker()
	default:
		log.Fatalf("unknown mode: %s (use 'api' or 'worker')", mode)
	}
}
