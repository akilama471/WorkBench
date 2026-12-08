package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// HealthProbe checks whether a started service is ready to accept traffic.
type HealthProbe interface {
	Check(ctx context.Context) error
}

// TCPProbe verifies that a TCP socket is listening on Host:Port.
type TCPProbe struct {
	Host    string
	Port    int
	Timeout time.Duration
}

func (p TCPProbe) Check(ctx context.Context) error {
	host := p.Host
	if host == "" {
		host = "127.0.0.1"
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = 500 * time.Millisecond
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", host, p.Port))
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

// HTTPProbe verifies that an HTTP endpoint responds with an expected status code.
type HTTPProbe struct {
	URL          string
	ExpectStatus int
	Timeout      time.Duration
}

func (p HTTPProbe) Check(ctx context.Context) error {
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = time.Second
	}
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()

	if p.ExpectStatus > 0 {
		if resp.StatusCode != p.ExpectStatus {
			return fmt.Errorf("unexpected status %d (want %d)", resp.StatusCode, p.ExpectStatus)
		}
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

// WaitReady polls probe with exponential backoff until it succeeds, exited is
// closed (indicating the process died early), or timeout elapses.
func WaitReady(ctx context.Context, probe HealthProbe, exited <-chan struct{}, timeout time.Duration) error {
	if probe == nil {
		return nil
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	backoff := 50 * time.Millisecond
	const maxBackoff = 500 * time.Millisecond

	var lastErr error
	for {
		select {
		case <-exited:
			return fmt.Errorf("process exited before becoming ready")
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("readiness check timed out: %w", lastErr)
			}
			return fmt.Errorf("readiness check timed out: %w", ctx.Err())
		default:
		}

		if err := probe.Check(ctx); err == nil {
			return nil
		} else {
			lastErr = err
		}

		timer := time.NewTimer(backoff)
		select {
		case <-exited:
			timer.Stop()
			return fmt.Errorf("process exited before becoming ready")
		case <-ctx.Done():
			timer.Stop()
			if lastErr != nil {
				return fmt.Errorf("readiness check timed out: %w", lastErr)
			}
			return fmt.Errorf("readiness check timed out: %w", ctx.Err())
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}
