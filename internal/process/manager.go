package process

type Manager interface {
	Start(config StartConfig) (*Process, error)
	Stop(pid int) error
	StopTree(pid int) error
	IsRunning(pid int) bool
	// Run executes a short-lived command (such as config validation or graceful
	// shutdown) and returns its combined stdout/stderr output.
	Run(config StartConfig) ([]byte, error)
}
