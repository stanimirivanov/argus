// Command predictive-ordered-schedule schedules a supplied offline check order.
package main

import (
	"os"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/predictive/adapters/replaycli"
)

var commandSpec = commandline.Spec{
	Name:     "predictive-ordered-schedule",
	Synopsis: "predictive-ordered-schedule < request.json",
	Role:     "offline serial scheduling for a supplied check order",
}

func main() {
	if code, handled := commandline.HandleMeta(os.Args[1:], os.Stdout, os.Stderr, commandSpec); handled {
		os.Exit(code)
	}
	if err := replaycli.RunOrderedSchedule(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		os.Exit(commandline.Report(os.Stderr, err))
	}
}
