package platform

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// VCRedistIssue reports a missing Microsoft Visual C++ runtime dependency that
// commonly prevents official PHP/Apache/MySQL Windows ZIP builds from starting.
// It returns an empty string when the runtime appears present or cannot be checked.
func VCRedistIssue() string {
	// Official Windows builds of PHP 8.x, Apache Lounge, and MySQL/MariaDB are
	// built against the Visual Studio 2015-2022 (VC14) runtime. Check only the
	// core DLLs common to x86/x64 redistributables to avoid false positives.
	required := []string{"vcruntime140.dll", "msvcp140.dll"}
	var missing []string
	for _, name := range required {
		h, err := windows.LoadLibrary(name)
		if err != nil {
			missing = append(missing, name)
			continue
		}
		_ = windows.FreeLibrary(h)
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"Microsoft Visual C++ Redistributable (Visual Studio 2015-2022, x64/x86 to match your package) appears to be missing (%s not found). "+
			"Official Apache/PHP/MySQL Windows ZIP builds need it to start. "+
			"Install the latest VC++ Redistributable from Microsoft (https://aka.ms/vs/17/release/vc_redist.x64.exe) and try again.",
		strings.Join(missing, ", "),
	)
}
