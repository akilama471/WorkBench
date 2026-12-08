package core

import (
	"fmt"

	"github.com/akilama471/WorkBench/internal/logger"
	"github.com/akilama471/WorkBench/internal/service"
)

// Orchestrator coordinates dependency-ordered start/stop and conflict checks
// across registered services.
type Orchestrator struct {
	mgr *service.Manager
	log *logger.Logger
}

// NewOrchestrator creates an Orchestrator wrapping svcMgr.
func NewOrchestrator(svcMgr *service.Manager, log *logger.Logger) *Orchestrator {
	return &Orchestrator{mgr: svcMgr, log: log}
}

// Start starts id after checking conflicts, shared ports (e.g. Apache vs Nginx),
// and starting any installed dependencies.
func (o *Orchestrator) Start(id string) error {
	return o.startVisited(id, make(map[string]bool))
}

func (o *Orchestrator) startVisited(id string, visiting map[string]bool) error {
	if visiting[id] {
		return fmt.Errorf("dependency cycle detected involving %s", id)
	}
	visiting[id] = true
	defer delete(visiting, id)

	svc, err := o.mgr.Get(id)
	if err != nil {
		return err
	}
	if !svc.IsInstalled() {
		return fmt.Errorf("%s: %w", id, service.ErrServiceNotInstalled)
	}
	if svc.Status() == service.StatusRunning {
		return nil
	}

	if err := o.checkConflicts(svc); err != nil {
		return err
	}

	if sup, ok := svc.(interface{ Definition() service.Definition }); ok {
		for _, depID := range sup.Definition().Dependencies() {
			dep, err := o.mgr.Get(depID)
			if err != nil || !dep.IsInstalled() {
				continue
			}
			if dep.Status() != service.StatusRunning {
				if err := o.startVisited(depID, visiting); err != nil {
					return fmt.Errorf("failed to start dependency %s for %s: %w", depID, id, err)
				}
			}
		}
	}

	return svc.Start()
}

// Stop stops id cleanly.
func (o *Orchestrator) Stop(id string) error {
	return o.mgr.Stop(id)
}

// Restart restarts id, ensuring dependencies remain running.
func (o *Orchestrator) Restart(id string) error {
	if err := o.Stop(id); err != nil {
		return err
	}
	return o.Start(id)
}

// StartAll starts all installed, non-conflicting services in dependency order.
func (o *Orchestrator) StartAll() error {
	var firstErr error
	for _, svc := range o.mgr.All() {
		if !svc.IsInstalled() || svc.Status() == service.StatusRunning {
			continue
		}
		if err := o.checkConflicts(svc); err != nil {
			if o.log != nil {
				o.log.Info(logger.CategoryService, "skipping service due to conflict", "id", svc.ID(), "reason", err.Error())
			}
			continue
		}
		if err := o.Start(svc.ID()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// StopAll stops all running services.
func (o *Orchestrator) StopAll() error {
	var firstErr error
	for _, svc := range o.mgr.All() {
		if svc.Status() == service.StatusRunning {
			if err := o.Stop(svc.ID()); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (o *Orchestrator) checkConflicts(target service.Service) error {
	targetPorts := servicePorts(target)

	var declaredConflicts []string
	if sup, ok := target.(interface{ Definition() service.Definition }); ok {
		declaredConflicts = sup.Definition().Conflicts()
	}

	for _, other := range o.mgr.All() {
		if other.ID() == target.ID() {
			continue
		}
		if other.Status() != service.StatusRunning {
			continue
		}

		for _, cID := range declaredConflicts {
			if other.ID() == cID {
				return fmt.Errorf("cannot start %s while %s is running", target.Name(), other.Name())
			}
		}
		if sup, ok := other.(interface{ Definition() service.Definition }); ok {
			for _, cID := range sup.Definition().Conflicts() {
				if cID == target.ID() {
					return fmt.Errorf("cannot start %s while %s is running", target.Name(), other.Name())
				}
			}
		}

		// Prevent two running services (e.g. Apache and Nginx) from sharing any port.
		otherPorts := servicePorts(other)
		for _, tp := range targetPorts {
			if tp.Port <= 0 {
				continue
			}
			for _, op := range otherPorts {
				if op.Port == tp.Port {
					return fmt.Errorf("cannot start %s: port %d (%s) is already assigned to running %s",
						target.Name(), tp.Port, tp.Name, other.Name())
				}
			}
		}
	}
	return nil
}

func servicePorts(svc service.Service) []service.PortSpec {
	if p, ok := svc.(interface{ Ports() []service.PortSpec }); ok {
		return p.Ports()
	}
	if port := svc.Port(); port > 0 {
		return []service.PortSpec{{Name: "default", Port: port}}
	}
	return nil
}
