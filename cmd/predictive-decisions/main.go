// Command predictive-decisions estimates cost and abstention for unlabeled targets.
package main

import (
	"os"

	"github.com/stanimirivanov/argus/internal/commandline"
	"github.com/stanimirivanov/argus/internal/predictive/adapters/replaycli"
)

var commandSpec = commandline.Spec{
	Name:     "predictive-decisions",
	Synopsis: "predictive-decisions -training-index <path> -constraints <path> < request.json",
	Role:     "offline decisions over prior controls for unlabeled candidates",
}

func main() {
	if code, handled := commandline.HandleMeta(os.Args[1:], os.Stdout, os.Stderr, commandSpec); handled {
		os.Exit(code)
	}
	if err := replaycli.RunDecisions(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		os.Exit(commandline.Report(os.Stderr, err))
	}
}
