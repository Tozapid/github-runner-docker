package autostart

import (
	"html"
	"os"
	"path/filepath"
	"strings"
)

func agentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", name+".plist")
}

func agent(program string) string {
	args := []string{program, HiddenFlag}
	if strings.HasSuffix(program, ".app") {
		args = []string{"/usr/bin/open", "-g", "-a", program, "--args", HiddenFlag}
	}
	var b strings.Builder
	for _, a := range args {
		b.WriteString("\t\t<string>" + html.EscapeString(a) + "</string>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + name + `</string>
	<key>AssociatedBundleIdentifiers</key>
	<string>` + name + `</string>
	<key>ProgramArguments</key>
	<array>
` + b.String() + `	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>LimitLoadToSessionType</key>
	<string>Aqua</string>
</dict>
</plist>
`
}

func enabled(p string) bool { return fileIs(agentPath(), agent(p)) }
func enable(p string) error { return writeFile(agentPath(), agent(p)) }
func disable() error        { return removeFile(agentPath()) }
