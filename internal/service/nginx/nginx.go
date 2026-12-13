package nginx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akilama471/WorkBench/internal/config"
	"github.com/akilama471/WorkBench/internal/filesystem"
	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/process"
	"github.com/akilama471/WorkBench/internal/service"
	"github.com/akilama471/WorkBench/internal/service/common"
)

const (
	defaultHTTPPort = 8080
	defaultFCGIPort = 9000
)

// Service supervises Nginx using the shared service.Supervisor.
type Service struct {
	*service.Supervisor
	env *service.Env
	def *Definition
}

// NewService creates a supervised Nginx service.
// Default HTTP port is 8080 so it can coexist with Apache on 80 unless reconfigured.
func NewService(paths *filesystem.Paths, proc process.Manager, log *logger.Logger, opts ...service.SupervisorOption) *Service {
	env := &service.Env{
		Paths:   paths,
		Process: proc,
		Log:     log,
	}
	def := &Definition{}
	return &Service{
		Supervisor: service.NewSupervisor(def, env, opts...),
		env:        env,
		def:        def,
	}
}

// IsInstalled reports whether an Nginx binary directory exists.
func (s *Service) IsInstalled() bool {
	binDir, _ := s.def.resolveBinDir(s.env)
	info, err := os.Stat(binDir)
	return err == nil && info.IsDir()
}

// SetPorts configures HTTP and HTTPS ports for Nginx.
func (s *Service) SetPorts(httpPort, httpsPort int) {
	if s.env.Ports == nil {
		s.env.Ports = make(map[string]int)
	}
	if httpPort > 0 {
		s.env.Ports["http"] = httpPort
	}
	if httpsPort > 0 {
		s.env.Ports["https"] = httpsPort
	}
}

// Definition declares Nginx's lifecycle for service.Supervisor.
type Definition struct{}

func (d *Definition) ID() string   { return "nginx" }
func (d *Definition) Name() string { return "Nginx" }
func (d *Definition) Kind() service.Kind {
	return service.KindWebServer
}

func (d *Definition) Ports(env *service.Env) []service.PortSpec {
	ports := []service.PortSpec{
		{Name: "http", Port: env.Port("http", defaultHTTPPort)},
	}
	if p := env.Port("https", 0); p > 0 {
		ports = append(ports, service.PortSpec{Name: "https", Port: p, SSL: true})
	}
	return ports
}

func (d *Definition) Dependencies() []string { return []string{"php-cgi"} }
func (d *Definition) Conflicts() []string    { return nil }

func (d *Definition) resolveBinDir(env *service.Env) (string, string) {
	return common.ResolveActiveOrLatestBinDir(
		filepath.Join(env.Paths.Bin(), "nginx"),
		filepath.Join(env.Paths.Active(), "nginx"),
		"nginx.exe",
		"nginx",
		filepath.Join("sbin", "nginx"),
	)
}

func (d *Definition) Resolve(env *service.Env) (*service.Installation, error) {
	binDir, ver := d.resolveBinDir(env)
	if info, err := os.Stat(binDir); err != nil || !info.IsDir() {
		return nil, service.ErrServiceNotInstalled
	}
	exe := common.ResolveExecutable(binDir, "nginx.exe", "nginx", filepath.Join("sbin", "nginx"))
	if exe == "" {
		return nil, fmt.Errorf("nginx executable not found in %s", binDir)
	}
	return &service.Installation{
		BinDir:     binDir,
		Executable: exe,
		ConfigPath: filepath.Join(env.Paths.NginxConfig(), "nginx.conf"),
		Version:    ver,
	}, nil
}

const nginxMainTemplate = `# Managed by WorkBench
worker_processes  1;
pid        "{{.PIDFile}}";
error_log  "{{.ErrorLog}}";

events {
    worker_connections  1024;
}

http {
    include       "{{.MimeTypes}}";
    default_type  application/octet-stream;
    access_log    "{{.AccessLog}}";
    sendfile      on;
    keepalive_timeout  65;

    server {
        listen       {{.HTTPPort}};
        server_name  localhost;
        root         "{{.WWWDir}}";
        index        index.php index.html index.htm;

        include "{{.ConfDGlob}}";

        location / {
            try_files $uri $uri/ /index.php?$query_string;
        }

        location ~ \.php$ {
            fastcgi_pass   127.0.0.1:{{.FCGIPort}};
            fastcgi_index  index.php;
            fastcgi_param  SCRIPT_FILENAME $document_root$fastcgi_script_name;
            include        "{{.FastCGIParams}}";
        }
    }

    include "{{.SitesGlob}}";
}
`

func (d *Definition) Prepare(env *service.Env, inst *service.Installation) error {
	etcDir := env.Paths.NginxConfig()
	sitesDir := filepath.Join(etcDir, "sites")
	confDDir := filepath.Join(etcDir, "conf.d")
	logsDir := env.Paths.NginxLogs()
	for _, dir := range []string{etcDir, sitesDir, confDDir, logsDir, filepath.Join(inst.BinDir, "temp"), filepath.Join(inst.BinDir, "logs")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	etcFastCGI := filepath.Join(etcDir, "fastcgi_params")
	if _, err := os.Stat(etcFastCGI); os.IsNotExist(err) {
		if err := os.WriteFile(etcFastCGI, []byte("fastcgi_param QUERY_STRING $query_string;\nfastcgi_param REQUEST_METHOD $request_method;\nfastcgi_param CONTENT_TYPE $content_type;\nfastcgi_param CONTENT_LENGTH $content_length;\nfastcgi_param SCRIPT_NAME $fastcgi_script_name;\nfastcgi_param REQUEST_URI $request_uri;\nfastcgi_param DOCUMENT_URI $document_uri;\nfastcgi_param DOCUMENT_ROOT $document_root;\nfastcgi_param SERVER_PROTOCOL $server_protocol;\nfastcgi_param GATEWAY_INTERFACE CGI/1.1;\nfastcgi_param SERVER_SOFTWARE nginx;\nfastcgi_param REMOTE_ADDR $remote_addr;\nfastcgi_param REMOTE_PORT $remote_port;\nfastcgi_param SERVER_ADDR $server_addr;\nfastcgi_param SERVER_PORT $server_port;\nfastcgi_param SERVER_NAME $server_name;\n"), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", etcFastCGI, err)
		}
	}

	confPath := filepath.Join(etcDir, "nginx.conf")
	if _, err := os.Stat(confPath); err == nil {
		return nil
	}

	mimeTypes := filepath.Join(inst.BinDir, "conf", "mime.types")
	if _, err := os.Stat(mimeTypes); err != nil {
		mimeTypes = filepath.Join(etcDir, "mime.types")
		_ = os.WriteFile(mimeTypes, []byte("types {\n    text/html html htm;\n    text/css css;\n    application/javascript js;\n    application/json json;\n}\n"), 0o644)
	}
	fcgiParams := filepath.Join(inst.BinDir, "conf", "fastcgi_params")
	if _, err := os.Stat(fcgiParams); err != nil {
		fcgiParams = filepath.Join(etcDir, "fastcgi_params")
		_ = os.WriteFile(fcgiParams, []byte("fastcgi_param QUERY_STRING $query_string;\nfastcgi_param REQUEST_METHOD $request_method;\nfastcgi_param CONTENT_TYPE $content_type;\nfastcgi_param CONTENT_LENGTH $content_length;\nfastcgi_param SCRIPT_NAME $fastcgi_script_name;\nfastcgi_param REQUEST_URI $request_uri;\nfastcgi_param DOCUMENT_URI $document_uri;\nfastcgi_param DOCUMENT_ROOT $document_root;\nfastcgi_param SERVER_PROTOCOL $server_protocol;\nfastcgi_param GATEWAY_INTERFACE CGI/1.1;\nfastcgi_param SERVER_SOFTWARE nginx;\nfastcgi_param REMOTE_ADDR $remote_addr;\nfastcgi_param REMOTE_PORT $remote_port;\nfastcgi_param SERVER_ADDR $server_addr;\nfastcgi_param SERVER_PORT $server_port;\nfastcgi_param SERVER_NAME $server_name;\n"), 0o644)
	}

	rendered, err := config.RenderTemplate("nginx.conf", nginxMainTemplate, struct {
		PIDFile       string
		ErrorLog      string
		AccessLog     string
		MimeTypes     string
		FastCGIParams string
		HTTPPort      int
		FCGIPort      int
		WWWDir        string
		SitesGlob     string
		ConfDGlob     string
	}{
		PIDFile:       filepath.ToSlash(filepath.Join(logsDir, "nginx.pid")),
		ErrorLog:      filepath.ToSlash(filepath.Join(logsDir, "error.log")),
		AccessLog:     filepath.ToSlash(filepath.Join(logsDir, "access.log")),
		MimeTypes:     filepath.ToSlash(mimeTypes),
		FastCGIParams: filepath.ToSlash(fcgiParams),
		HTTPPort:      env.Port("http", defaultHTTPPort),
		FCGIPort:      env.Port("fcgi", defaultFCGIPort),
		WWWDir:        filepath.ToSlash(env.Paths.WWW()),
		SitesGlob:     filepath.ToSlash(filepath.Join(sitesDir, "*.conf")),
		ConfDGlob:     filepath.ToSlash(filepath.Join(confDDir, "*.conf")),
	})
	if err != nil {
		return err
	}
	return config.NewManager().Save(confPath, rendered)
}

func (d *Definition) Validate(env *service.Env, inst *service.Installation) error {
	if inst == nil || inst.Executable == "" || inst.ConfigPath == "" {
		return nil
	}
	out, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       []string{"-t", "-p", inst.BinDir, "-c", inst.ConfigPath},
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("nginx -t failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d *Definition) Command(env *service.Env, inst *service.Installation) process.StartConfig {
	return process.StartConfig{
		Executable: inst.Executable,
		// daemon off keeps Nginx attached to our Job Object / process group.
		Args:      []string{"-p", inst.BinDir, "-c", inst.ConfigPath, "-g", "daemon off;"},
		Directory: inst.BinDir,
	}
}

func (d *Definition) Shutdown(env *service.Env, inst *service.Installation, pid int) error {
	if inst == nil || inst.Executable == "" {
		return fmt.Errorf("no installation")
	}
	_, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       []string{"-p", inst.BinDir, "-c", inst.ConfigPath, "-s", "quit"},
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	return err
}

func (d *Definition) Reload(env *service.Env, inst *service.Installation) error {
	if inst == nil || inst.Executable == "" {
		return fmt.Errorf("no installation")
	}
	out, err := env.Process.Run(process.StartConfig{
		Executable: inst.Executable,
		Args:       []string{"-p", inst.BinDir, "-c", inst.ConfigPath, "-s", "reload"},
		Directory:  inst.BinDir,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		return fmt.Errorf("nginx reload failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (d *Definition) Probe(env *service.Env, inst *service.Installation) service.HealthProbe {
	return service.TCPProbe{Host: "127.0.0.1", Port: env.Port("http", defaultHTTPPort)}
}

func (d *Definition) PIDFile(env *service.Env, inst *service.Installation) string {
	return filepath.Join(env.Paths.NginxLogs(), "nginx.pid")
}

func (d *Definition) Logs(env *service.Env) []service.LogSource {
	return []service.LogSource{
		{Name: "Error Log", Path: filepath.Join(env.Paths.NginxLogs(), "error.log")},
		{Name: "Access Log", Path: filepath.Join(env.Paths.NginxLogs(), "access.log")},
	}
}
