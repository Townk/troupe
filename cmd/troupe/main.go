// troupe — the standalone themed-dialog binary. Dispatch, subcommands, flags,
// and help live in internal/cli; this is a thin wrapper. See
// docs/specifications/troupe-design.md and
// docs/architecture/adrs/0001-troupe-charter.md.
package main

import (
	"os"

	"github.com/Townk/troupe/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args)) }
