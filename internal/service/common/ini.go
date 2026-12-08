package common

import (
	"fmt"
	"strings"
)

// SyncMySQLStyleINI updates managed keys (basedir, datadir, port, pid-file,
// log-error) in a MariaDB/MySQL my.ini or my.cnf file while preserving all
// custom user directives.
func SyncMySQLStyleINI(content, baseDir, dataDir, pidFile, errLog string, port int) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	section := ""
	seen := map[string]bool{}

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(trimmed[:eq]))
		if section == "mysqld" {
			switch key {
			case "basedir":
				lines[i] = "basedir=" + baseDir
				seen["basedir"] = true
			case "datadir":
				lines[i] = "datadir=" + dataDir
				seen["datadir"] = true
			case "port":
				lines[i] = fmt.Sprintf("port=%d", port)
				seen["port"] = true
			case "pid-file":
				lines[i] = "pid-file=" + pidFile
				seen["pid-file"] = true
			case "log-error":
				lines[i] = "log-error=" + errLog
				seen["log-error"] = true
			}
		} else if section == "client" && key == "port" {
			lines[i] = fmt.Sprintf("port=%d", port)
		}
	}

	var missing []string
	if !seen["basedir"] {
		missing = append(missing, "basedir="+baseDir)
	}
	if !seen["datadir"] {
		missing = append(missing, "datadir="+dataDir)
	}
	if !seen["port"] {
		missing = append(missing, fmt.Sprintf("port=%d", port))
	}
	if !seen["pid-file"] {
		missing = append(missing, "pid-file="+pidFile)
	}
	if !seen["log-error"] {
		missing = append(missing, "log-error="+errLog)
	}
	if len(missing) > 0 {
		inserted := false
		for i, line := range lines {
			if strings.EqualFold(strings.TrimSpace(line), "[mysqld]") {
				head := append([]string{}, lines[:i+1]...)
				head = append(head, missing...)
				lines = append(head, lines[i+1:]...)
				inserted = true
				break
			}
		}
		if !inserted {
			lines = append(lines, "[mysqld]")
			lines = append(lines, missing...)
		}
	}

	return strings.Join(lines, "\n")
}
