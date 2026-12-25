// Installer engine: native build target guidance, printed by `gogogo help build`.
// The compact help index and per-verb pages live in help.go/help_topics.go.
package installer

import (
	"fmt"
	"io"
)

func printBuildGuidance(w io.Writer) {
	fmt.Fprintln(w, "", SyncPrerequisites)
	fmt.Fprintln(w, "", DesktopPrerequisites)
	fmt.Fprintln(w, "", GuiPrerequisites)
	fmt.Fprintln(w, "", MygoPrerequisites)
	fmt.Fprintln(w, "", MobilePrerequisites)
}
