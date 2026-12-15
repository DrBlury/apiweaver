// Package probe adapts context-aware pings, SQL databases, MongoDB and HTTP
// dependencies into service checks. Use [Parallel] for independent checks.
// With APIWeaver, register the resulting function with info.WithReadinessChecks.
// For standalone use, supply a context with a deadline.
package probe
