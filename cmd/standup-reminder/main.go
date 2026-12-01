//go:build windows

package main

import (
	"flag"
	"os"

	"standup-reminder/internal/config"
	"standup-reminder/internal/platform"
)

func main() {
	action := flag.String("action", "", "Protocol action forwarded from Windows Toast notification")
	flag.Parse()

	// Fast path: invoked by Windows Shell when the user clicks a Toast action button.
	if *action != "" {
		platform.ForwardActionToRunningInstance(*action)
		return
	}

	cfgPath, err := config.DefaultPath()
	if err != nil {
		cfgPath = "config.json"
	}

	if err := platform.Run(cfgPath); err != nil {
		os.Exit(1)
	}
}
