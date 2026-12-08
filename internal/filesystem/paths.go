package filesystem

import (
	"path/filepath"
)

type Paths struct {
	root string
}

func NewPaths(root string) *Paths {
	return &Paths{root: filepath.Clean(root)}
}

func (p *Paths) Root() string {
	return p.root
}

func (p *Paths) Bin() string {
	return filepath.Join(p.root, "bin")
}

func (p *Paths) Active() string {
	return filepath.Join(p.root, "active")
}

func (p *Paths) WWW() string {
	return filepath.Join(p.root, "www")
}

func (p *Paths) Data() string {
	return filepath.Join(p.root, "data")
}

func (p *Paths) Etc() string {
	return filepath.Join(p.root, "etc")
}

func (p *Paths) Logs() string {
	return filepath.Join(p.root, "logs")
}

func (p *Paths) Backup() string {
	return filepath.Join(p.root, "backup")
}

func (p *Paths) Packages() string {
	return filepath.Join(p.root, "packages")
}

func (p *Paths) Cache() string {
	return filepath.Join(p.root, "cache")
}

func (p *Paths) Database() string {
	return filepath.Join(p.root, "workbench.db")
}

func (p *Paths) ApacheBin(version string) string {
	return filepath.Join(p.Bin(), "apache", version)
}

func (p *Paths) PHPBin(version string) string {
	return filepath.Join(p.Bin(), "php", version)
}

func (p *Paths) MariaDBBin(version string) string {
	return filepath.Join(p.Bin(), "mariadb", version)
}

func (p *Paths) MySQLBin(version string) string {
	return filepath.Join(p.Bin(), "mysql", version)
}

func (p *Paths) ActivePHP() string {
	return filepath.Join(p.Active(), "php")
}

func (p *Paths) ApacheConfig() string {
	return filepath.Join(p.Etc(), "apache")
}

func (p *Paths) PHPConfig() string {
	return filepath.Join(p.Etc(), "php")
}

func (p *Paths) MariaDBConfig() string {
	return filepath.Join(p.Etc(), "mariadb")
}

func (p *Paths) MySQLConfig() string {
	return filepath.Join(p.Etc(), "mysql")
}

func (p *Paths) MariaDBData() string {
	return filepath.Join(p.Data(), "mariadb")
}

func (p *Paths) MySQLData() string {
	return filepath.Join(p.Data(), "mysql")
}

func (p *Paths) ApacheLogs() string {
	return filepath.Join(p.Logs(), "apache")
}

func (p *Paths) PHPLogs() string {
	return filepath.Join(p.Logs(), "php")
}

func (p *Paths) MariaDBLogs() string {
	return filepath.Join(p.Logs(), "mariadb")
}

func (p *Paths) MySQLLogs() string {
	return filepath.Join(p.Logs(), "mysql")
}

func (p *Paths) CacheDownloads() string {
	return filepath.Join(p.Cache(), "downloads")
}

func (p *Paths) Apps() string {
	return filepath.Join(p.root, "apps")
}

func (p *Paths) NginxBin(version string) string {
	return filepath.Join(p.Bin(), "nginx", version)
}

func (p *Paths) MailpitBin(version string) string {
	return filepath.Join(p.Bin(), "mailpit", version)
}

func (p *Paths) NodeBin(version string) string {
	return filepath.Join(p.Bin(), "node", version)
}

func (p *Paths) PythonBin(version string) string {
	return filepath.Join(p.Bin(), "python", version)
}

func (p *Paths) ActiveNode() string {
	return filepath.Join(p.Active(), "node")
}

func (p *Paths) ActivePython() string {
	return filepath.Join(p.Active(), "python")
}

func (p *Paths) NginxConfig() string {
	return filepath.Join(p.Etc(), "nginx")
}

func (p *Paths) MailpitConfig() string {
	return filepath.Join(p.Etc(), "mailpit")
}

func (p *Paths) SSLDir() string {
	return filepath.Join(p.Etc(), "ssl")
}

func (p *Paths) SSLCADir() string {
	return filepath.Join(p.SSLDir(), "ca")
}

func (p *Paths) SSLSitesDir() string {
	return filepath.Join(p.SSLDir(), "sites")
}

func (p *Paths) MailpitData() string {
	return filepath.Join(p.Data(), "mailpit")
}

func (p *Paths) NginxLogs() string {
	return filepath.Join(p.Logs(), "nginx")
}

func (p *Paths) MailpitLogs() string {
	return filepath.Join(p.Logs(), "mailpit")
}

func (p *Paths) PhpMyAdminDir() string {
	return filepath.Join(p.Apps(), "phpmyadmin")
}

func (p *Paths) CacheExtract() string {
	return filepath.Join(p.Cache(), "extract")
}
