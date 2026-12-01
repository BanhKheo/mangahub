package main

import (
	"os"

	"mangahub/frontend/cli"
)

func main() {
	os.Exit(cli.Run(serverStartCmd()))
}
