// Command toyoko-agent runs on each VPS and is the only part of Toyoko that
// touches Docker. It is a stub until Phase 6 (see docs/plan.md); until then
// toyoko-server talks to the local Docker directly.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "toyoko-agent is not implemented yet (Phase 6); run toyoko-server instead")
	os.Exit(1)
}
