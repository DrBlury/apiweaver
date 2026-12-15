package info

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/drblury/apiweaver/probe"
)

type probePayload struct {
	Status  string   `json:"status"`
	Details []string `json:"details,omitempty"`
}

func (ih *InfoHandler) respondProbe(w http.ResponseWriter, r *http.Request, statusCode int, state string, details ...string) {
	w.Header().Set("Cache-Control", "no-store")
	payload := probePayload{Status: state}
	if len(details) > 0 {
		payload.Details = append(payload.Details, details...)
	}
	ih.RespondWithJSON(w, r, statusCode, payload)
}

func (ih *InfoHandler) runChecks(ctx context.Context, checks []ProbeFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(checks) == 0 {
		return nil
	}

	timeout := ih.probeTimeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	for idx, check := range checks {
		if check == nil {
			continue
		}

		if err := probeCtx.Err(); err != nil {
			return err
		}
		if err := check(probeCtx); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return fmt.Errorf("probe %d timed out: %w", idx+1, err)
			}
			if errors.Is(err, context.Canceled) {
				return fmt.Errorf("probe %d was cancelled: %w", idx+1, err)
			}
			return fmt.Errorf("probe %d failed: %w", idx+1, err)
		}
	}

	return probeCtx.Err()
}

// Allocate independent execution slots once, at registration. Checks still
// run in order. A stalled callback only holds its own slot across requests.
func boundedChecks(checks []ProbeFunc) []ProbeFunc {
	filtered := filterProbes(checks)
	for i, check := range filtered {
		filtered[i] = probe.Parallel(check)
	}
	return filtered
}

func filterProbes(checks []ProbeFunc) []ProbeFunc {
	if len(checks) == 0 {
		return nil
	}

	filtered := make([]ProbeFunc, 0, len(checks))
	for _, check := range checks {
		if check != nil {
			filtered = append(filtered, check)
		}
	}

	if len(filtered) == 0 {
		return nil
	}

	return filtered
}
