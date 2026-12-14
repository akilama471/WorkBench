package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/akilama471/WorkBench/internal/app"
	"github.com/akilama471/WorkBench/internal/site"
	"github.com/akilama471/WorkBench/internal/version"
	"github.com/akilama471/WorkBench/internal/winsvc"
)

// Run executes the WorkBench command line interface.
func Run() {
	args := os.Args[1:]

	// Handle informational commands before touching the filesystem or database.
	// A version/help query should work even if the environment is not initialized.
	if len(args) == 1 {
		switch args[0] {
		case "version", "--version":
			fmt.Print(version.Full())
			return
		case "help", "--help", "-h":
			printUsage()
			return
		}
	}

	rootDir := resolveRootDir()

	application, err := app.New(rootDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer application.Close()

	if err := application.Startup(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(args) == 0 {
		printUsage()
		os.Exit(0)
	}

	cmd := args[0]
	cmdArgs := args[1:]

	switch cmd {
	case "status":
		handleStatus(application)
	case "start":
		handleServiceCommand(application, "start", cmdArgs)
	case "stop":
		handleServiceCommand(application, "stop", cmdArgs)
	case "restart":
		handleServiceCommand(application, "restart", cmdArgs)
	case "php":
		handlePHPCommand(application, cmdArgs)
	case "project":
		handleProjectCommand(application, cmdArgs)
	case "site":
		handleSiteCommand(application, cmdArgs)
	case "ssl":
		handleSSLCommand(application, cmdArgs)
	case "node":
		handleNodeCommand(application, cmdArgs)
	case "python":
		handlePythonCommand(application, cmdArgs)
	case "phpmyadmin":
		handlePhpMyAdminCommand(application, cmdArgs)
	case "ports":
		handlePortsCommand(application, cmdArgs)
	case "install", "-install":
		handleInstallCommand(application, cmdArgs)
	case "packages", "package":
		handlePackagesCommand(application, cmdArgs)
	case "service":
		handleWindowsServiceCommand(application, cmdArgs)
	case "version", "--version":
		fmt.Print(version.Full())
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func resolveRootDir() string {
	if envRoot := os.Getenv("WORKBENCH_ROOT"); envRoot != "" {
		return envRoot
	}

	exe, err := os.Executable()
	if err == nil {
		return filepath.Dir(exe)
	}

	return "."
}

func printUsage() {
	fmt.Println("WorkBench - Local Development Environment Manager")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  workbench status                     Show status of all services")
	fmt.Println("  workbench start <service>            Start a service (apache, nginx, mariadb, mysql, mailpit)")
	fmt.Println("  workbench stop <service>             Stop a service")
	fmt.Println("  workbench restart <service>          Restart a service")
	fmt.Println("  workbench php list                   List installed PHP versions")
	fmt.Println("  workbench php current                Show active PHP version")
	fmt.Println("  workbench php use <version>          Switch active PHP version")
	fmt.Println("  workbench node list|use <version>    Manage Node.js versions")
	fmt.Println("  workbench python list|use <version>  Manage Python versions")
	fmt.Println("  workbench site list|add|remove|hosts Manage local virtual domains (*.test)")
	fmt.Println("  workbench ssl trust|untrust          Install/remove local Root CA")
	fmt.Println("  workbench phpmyadmin configure       Configure phpMyAdmin & phpmyadmin.test")
	fmt.Println("  workbench ports <port>               Check if a TCP port is free")
	fmt.Println("  workbench project list               List all tracked local projects")
	fmt.Println("  workbench project scan               Scan www/ directory for local projects")
	fmt.Println("  workbench project add <path>         Register a custom project path")
	fmt.Println("  workbench project remove <path>      Unregister a tracked project")
	fmt.Println("  workbench project domain <path> ...  Configure per-project *.test domain and vhost")
	fmt.Println("  workbench project open <path>        Open project folder, editor, .htaccess, or vhost")
	fmt.Println("  workbench project browse <path>      Open project *.test URL in browser")
	fmt.Println("  workbench install <service> <version> Install a package from the bundled catalog")
	fmt.Println("  workbench install <service> <zip>    Extract and install runtime package from zip")
	fmt.Println("  workbench packages list [service]    List packages available in the catalog")
	fmt.Println("  workbench -install <service> <zip>   Extract and install runtime package from zip")
	fmt.Println("  workbench version                    Show version information")
	fmt.Println()
	fmt.Println("Services: apache, mariadb, mysql, php")
}

func handleStatus(application *app.Application) {
	services := []string{"apache", "mariadb", "mysql"}

	for _, svcID := range services {
		svc, err := application.ServiceManager.GetService(svcID)
		if err != nil {
			fmt.Printf("%-10s  Unknown\n", capitalise(svcID))
			continue
		}
		if !svc.IsInstalled() {
			fmt.Printf("%-10s  Not Installed\n", svc.Name())
		} else {
			fmt.Printf("%-10s  %s\n", svc.Name(), svc.Status())
		}
	}

	phpVersion, err := application.CurrentPHPVersion()
	if err != nil {
		phpVersion = "none"
	}
	if phpVersion == "" {
		phpVersion = "none"
	}
	fmt.Printf("%-10s  %s\n", "PHP", phpVersion)
}

func handleServiceCommand(application *app.Application, action string, args []string) {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: workbench %s <service>\n", action)
		os.Exit(1)
	}

	serviceID := strings.ToLower(args[0])

	switch action {
	case "start":
		if err := application.StartService(serviceID); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s started successfully.\n", capitalise(serviceID))
	case "stop":
		if err := application.StopService(serviceID); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s stopped successfully.\n", capitalise(serviceID))
	case "restart":
		if err := application.RestartService(serviceID); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s restarted successfully.\n", capitalise(serviceID))
	}
}

func handlePHPCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: workbench php <list|current|use> [version]\n")
		os.Exit(1)
	}

	switch args[0] {
	case "list":
		versions, err := application.ListPHPVersions()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(versions) == 0 {
			fmt.Println("No PHP versions installed.")
			return
		}
		active, _ := application.CurrentPHPVersion()
		for _, v := range versions {
			if v == active {
				fmt.Printf("  * %s (active)\n", v)
			} else {
				fmt.Printf("    %s\n", v)
			}
		}
	case "current":
		version, err := application.CurrentPHPVersion()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if version == "" || version == "none" {
			fmt.Println("No active PHP version.")
		} else {
			fmt.Println(version)
		}
	case "use":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: workbench php use <version>\n")
			os.Exit(1)
		}
		if err := application.SwitchPHPVersion(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("PHP version switched to %s.\n", args[1])
	default:
		fmt.Fprintf(os.Stderr, "Unknown PHP command: %s\n", args[0])
		fmt.Fprintf(os.Stderr, "Usage: workbench php <list|current|use> [version]\n")
		os.Exit(1)
	}
}

func handleProjectCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintf(os.Stderr, "Usage: workbench project <list|scan|add|remove> [path]\n")
		os.Exit(1)
	}

	switch args[0] {
	case "list":
		details, err := application.ListProjectDetails()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(details) == 0 {
			fmt.Println("No projects tracked. Run 'workbench project scan' to discover projects in www/")
			return
		}
		fmt.Printf("%-18s  %-10s  %-22s  %-8s  %s\n", "NAME", "TYPE", "DOMAIN", "SERVER", "PATH")
		fmt.Println(strings.Repeat("-", 90))
		for _, d := range details {
			dom := "-"
			srv := "-"
			if d.Site != nil {
				dom = d.Site.Domain
				srv = d.Site.WebServer
			}
			fmt.Printf("%-18s  %-10s  %-22s  %-8s  %s\n", d.Project.Name, d.Project.Type, dom, srv, d.Project.Path)
		}

	case "scan":
		fmt.Println("Scanning www/ for local web projects...")
		projects, err := application.ScanProjects()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(projects) == 0 {
			fmt.Println("No projects found in www/ directory.")
			return
		}
		fmt.Printf("Scan complete. Discovered %d project(s):\n\n", len(projects))
		fmt.Printf("%-20s  %-12s  %s\n", "NAME", "TYPE", "PATH")
		fmt.Println(strings.Repeat("-", 60))
		for _, p := range projects {
			fmt.Printf("%-20s  %-12s  %s\n", p.Name, p.Type, p.Path)
		}

	case "add":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: workbench project add <path>\n")
			os.Exit(1)
		}
		p, err := application.AddProject(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Project '%s' (%s) registered successfully at %s\n", p.Name, p.Type, p.Path)

	case "remove":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: workbench project remove <path>\n")
			os.Exit(1)
		}
		if err := application.RemoveProject(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Project at '%s' removed from tracked list.\n", args[1])

	case "domain":
		handleProjectDomainCommand(application, args[1:])

	case "open":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: workbench project open <path> [--editor|--htaccess|--vhost]\n")
			os.Exit(1)
		}
		mode := ""
		for _, a := range args[2:] {
			switch a {
			case "--editor":
				mode = "editor"
			case "--htaccess":
				mode = "htaccess"
			case "--vhost":
				mode = "vhost"
			}
		}
		var err error
		switch mode {
		case "editor":
			err = application.OpenProjectInEditor(args[1])
		case "htaccess", "vhost":
			err = application.OpenProjectConfigInEditor(args[1], mode)
		default:
			err = application.OpenProjectFolder(args[1])
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

	case "browse":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: workbench project browse <path>\n")
			os.Exit(1)
		}
		if err := application.OpenProjectURL(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "Unknown project command: %s\n", args[0])
		fmt.Fprintf(os.Stderr, "Usage: workbench project <list|scan|add|remove|domain|open|browse> [args]\n")
		os.Exit(1)
	}
}

func handleProjectDomainCommand(application *app.Application, args []string) {
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: workbench project domain <path> <enable|disable> [--domain x.test] [--server apache|nginx] [--php ver] [--root dir] [--ssl]\n")
		os.Exit(1)
	}
	projPath := args[0]
	action := args[1]

	cfg, err := application.GetProjectSettings(projPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	switch action {
	case "disable":
		cfg.Enabled = false
	case "enable":
		cfg.Enabled = true
		for i := 2; i < len(args); i++ {
			switch args[i] {
			case "--domain":
				if i+1 < len(args) {
					cfg.Domain = args[i+1]
					i++
				}
			case "--server":
				if i+1 < len(args) {
					cfg.WebServer = args[i+1]
					i++
				}
			case "--php":
				if i+1 < len(args) {
					cfg.PHPVersion = args[i+1]
					i++
				}
			case "--root":
				if i+1 < len(args) {
					cfg.DocumentRoot = args[i+1]
					i++
				}
			case "--ssl":
				cfg.SSL = true
			}
		}
	default:
		fmt.Fprintf(os.Stderr, "Unknown domain action: %s (want enable or disable)\n", action)
		os.Exit(1)
	}

	warnings, err := application.SaveProjectSettings(projPath, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
	}
	if cfg.Enabled {
		fmt.Printf("Project domain %s (%s) saved.\n", cfg.Domain, cfg.WebServer)
	} else {
		fmt.Println("Project domain disabled.")
	}
}

func handleInstallCommand(application *app.Application, args []string) {
	if len(args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: workbench install <service> <version>\n")
		fmt.Fprintf(os.Stderr, "   or: workbench install <service> <path_to_zip>\n")
		fmt.Fprintf(os.Stderr, "   or: workbench -install <service> <path_to_zip>\n")
		os.Exit(1)
	}

	serviceType := args[0]
	source := args[1]

	if looksLikeZipPath(source) {
		fmt.Printf("Extracting and installing %s from %s...\n", capitalise(serviceType), source)
		version, err := application.InstallPackage(serviceType, source)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("%s version %s installed successfully to bin/%s/%s.\n", capitalise(serviceType), version, strings.ToLower(serviceType), version)
		return
	}

	fmt.Printf("Downloading %s %s from the package catalog...\n", capitalise(serviceType), source)
	version, err := application.InstallCatalogPackage(serviceType, source)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		fmt.Fprintf(os.Stderr, "Run 'workbench packages list' to see available versions.\n")
		os.Exit(1)
	}
	fmt.Printf("%s version %s installed successfully.\n", capitalise(serviceType), version)
}

// looksLikeZipPath reports whether the argument is a local archive rather than
// a catalog version. Versions never contain path separators or a .zip suffix.
func looksLikeZipPath(arg string) bool {
	if strings.HasSuffix(strings.ToLower(arg), ".zip") {
		return true
	}
	if strings.ContainsAny(arg, `/\`) {
		return true
	}
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir()
}

func handlePackagesCommand(application *app.Application, args []string) {
	action := "list"
	filter := ""
	if len(args) > 0 {
		action = args[0]
	}
	if len(args) > 1 {
		filter = args[1]
	}

	switch action {
	case "list":
		packages := application.CatalogPackages()
		if len(packages) == 0 {
			fmt.Println("No catalog packages are available for this platform.")
			return
		}

		printed := 0
		fmt.Printf("%-12s %-10s %-16s %-10s %s\n", "PACKAGE", "VERSION", "PLATFORM/ARCH", "TYPE", "STATUS")
		for _, p := range packages {
			if filter != "" && !strings.EqualFold(p.ID, filter) {
				continue
			}
			status := "available"
			if p.Installed {
				status = "installed"
			}
			fmt.Printf("%-12s %-10s %-16s %-10s %s\n", p.ID, p.Version, p.Platform+"/"+p.Arch, p.Type, status)
			printed++
		}
		if printed == 0 {
			fmt.Printf("No catalog packages matched %q.\n", filter)
		}
	case "refresh":
		fmt.Println("The package catalog is bundled with this WorkBench build; there is nothing to refresh.")
	default:
		fmt.Fprintf(os.Stderr, "Usage: workbench packages list [service]\n")
		os.Exit(1)
	}
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func handleWindowsServiceCommand(application *app.Application, args []string) {
	if len(args) < 1 {
		os.Exit(1)
	}

	action := args[0]
	switch action {
	case "run":
		delayMs := 0
		var services []string
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &delayMs)
		}
		if len(args) > 2 {
			services = args[2:]
		}

		winsvc.RunAsService(application, services, delayMs)
	case "install":
		delayMs := 0
		var services []string
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &delayMs)
		}
		if len(args) > 2 {
			services = args[2:]
		}

		err := winsvc.InstallService(delayMs, services)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Install failed: %v\n", err)
			os.Exit(1)
		}
	case "remove":
		err := winsvc.RemoveService()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Remove failed: %v\n", err)
			os.Exit(1)
		}
	}
}

func handleSiteCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: workbench site <list|add|remove|hosts>")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		sites, err := application.ListSites()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(sites) == 0 {
			fmt.Println("No virtual sites configured.")
			return
		}
		for _, s := range sites {
			ssl := "http"
			if s.SSLEnabled {
				ssl = "https"
			}
			fmt.Printf("%-24s %-8s %-6s %s\n", s.Domain, s.WebServer, ssl, s.DocumentRoot)
		}
	case "add":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: workbench site add <domain> <docroot> [apache|nginx] [--ssl]")
			os.Exit(1)
		}
		server := "apache"
		sslOn := false
		for _, a := range args[3:] {
			if a == "--ssl" {
				sslOn = true
			} else if a == "apache" || a == "nginx" {
				server = a
			}
		}
		if err := application.AddSite(&site.Site{
			Domain:       args[1],
			DocumentRoot: args[2],
			WebServer:    server,
			SSLEnabled:   sslOn,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Site added:", args[1])
	case "remove":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: workbench site remove <domain>")
			os.Exit(1)
		}
		if err := application.RemoveSite(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Site removed:", args[1])
	case "hosts":
		if err := application.SyncHosts(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Hosts file synchronized.")
	default:
		fmt.Fprintf(os.Stderr, "Unknown site command: %s\n", args[0])
		os.Exit(1)
	}
}

func handleSSLCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: workbench ssl <trust|untrust>")
		os.Exit(1)
	}
	switch args[0] {
	case "trust":
		if err := application.TrustSSLCA(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("WorkBench Root CA installed in system trust store.")
	case "untrust":
		if err := application.UntrustSSLCA(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("WorkBench Root CA removed from system trust store.")
	default:
		fmt.Fprintf(os.Stderr, "Unknown ssl command: %s\n", args[0])
		os.Exit(1)
	}
}

func handleNodeCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: workbench node <list|use>")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		vers, err := application.ListNodeVersions()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		for _, v := range vers {
			fmt.Println(v)
		}
	case "use":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: workbench node use <version>")
			os.Exit(1)
		}
		if err := application.SwitchNodeVersion(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Node.js switched to", args[1])
	default:
		fmt.Fprintf(os.Stderr, "Unknown node command: %s\n", args[0])
		os.Exit(1)
	}
}

func handlePythonCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: workbench python <list|use>")
		os.Exit(1)
	}
	switch args[0] {
	case "list":
		vers, err := application.ListPythonVersions()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		for _, v := range vers {
			fmt.Println(v)
		}
	case "use":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: workbench python use <version>")
			os.Exit(1)
		}
		if err := application.SwitchPythonVersion(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Python switched to", args[1])
	default:
		fmt.Fprintf(os.Stderr, "Unknown python command: %s\n", args[0])
		os.Exit(1)
	}
}

func handlePhpMyAdminCommand(application *app.Application, args []string) {
	if len(args) == 0 || args[0] != "configure" {
		fmt.Fprintln(os.Stderr, "Usage: workbench phpmyadmin configure [apache|nginx] [db_port]")
		os.Exit(1)
	}
	server := "apache"
	if len(args) >= 2 && (args[1] == "apache" || args[1] == "nginx") {
		server = args[1]
	}
	if err := application.ConfigurePhpMyAdmin(3306, server, false); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("phpMyAdmin configured: http://phpmyadmin.test and http://localhost/phpmyadmin")
}

func handlePortsCommand(application *app.Application, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: workbench ports <port>")
		os.Exit(1)
	}
	var port int
	if _, err := fmt.Sscanf(args[0], "%d", &port); err != nil || port <= 0 {
		fmt.Fprintf(os.Stderr, "Invalid port: %s\n", args[0])
		os.Exit(1)
	}
	free, owner, hasOwner := application.CheckPort(port)
	if free {
		fmt.Printf("Port %d is free\n", port)
		return
	}
	if hasOwner {
		fmt.Printf("Port %d is in use by %s (pid %d)\n", port, owner.Name, owner.PID)
	} else {
		fmt.Printf("Port %d is in use\n", port)
	}
}
