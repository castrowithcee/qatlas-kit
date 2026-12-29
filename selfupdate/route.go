package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// Route is the verified way from the running version to a release. It can only be made by Client.Route.
type Route struct {
	current  string
	first    Target
	versions []string
	// bounded reports that the first version names an oldest direct version.
	bounded bool
}

// Versions lists the versions that are installed one after the other; the last one is the chosen release.
func (r *Route) Versions() []string { return slices.Clone(r.versions) }

// RouteError reports an intermediate version that the chosen release requires and that cannot be used.
type RouteError struct {
	// Version is the intermediate version.
	Version string
	// Err is why it cannot be used, such as a *TargetError.
	Err error
}

func (e *RouteError) Error() string {
	return "required intermediate release " + e.Version + ": " + e.Err.Error()
}

func (e *RouteError) Unwrap() error { return e.Err }

// TransitionPendingError reports that an update stopped because the installed program has a transition that
// is not complete. Once it is, a new update goes on from there.
type TransitionPendingError struct {
	// Version is the installed version with the pending transition.
	Version string
	// Target is the release the update was meant to reach.
	Target string
}

func (e *TransitionPendingError) Error() string {
	return "update to " + e.Target + " stopped: version " + e.Version + " is installed and has a pending transition"
}

// Route determines which versions an update to target installs one after the other, without changing
// anything and without downloading an archive. A release that names an oldest direct version above the
// running version is preceded by exactly that version, for which the same applies. An older target is always
// its own only step. Without Client.ContinueArgs a required intermediate version is a *DirectUpdateError.
func (c *Client) Route(ctx context.Context, target Target) (*Route, error) {
	p, err := c.validate()
	if err != nil {
		return nil, err
	}
	step := target
	var versions []string
	// Every step lies below the one it precedes and above the running version, so the loop ends.
	for {
		oldest, direct, err := c.checkStep(ctx, p, step)
		if err != nil {
			if len(versions) > 0 {
				err = &RouteError{step.Version, err}
			}
			return nil, err
		}
		versions = append(versions, step.Version)
		if direct {
			slices.Reverse(versions)
			return &Route{c.CurrentVersion, step, versions, oldest != ""}, nil
		}
		if step, err = c.Target(ctx, oldest); err != nil {
			return nil, &RouteError{oldest, err}
		}
	}
}

// checkStep verifies the signed metadata of step and returns its oldest direct version, if it has one, and
// whether the running version updates to it directly.
func (c *Client) checkStep(ctx context.Context, p policy, step Target) (oldest string, direct bool, err error) {
	m, err := c.verifyMetadata(ctx, p, step)
	if err != nil {
		return "", false, err
	}
	oldest, boundary, err := c.oldestDirect(ctx, p, step, m.version, m.checksums)
	if err != nil {
		return "", false, err
	}
	switch {
	case oldest == "" || p.current.compare(boundary) >= 0:
		return oldest, true, nil
	case len(c.ContinueArgs) == 0:
		return "", false, &DirectUpdateError{step.Version, oldest}
	case boundary.compare(m.version) >= 0:
		return "", false, &TargetError{step.Version, TargetIneligible}
	}
	return oldest, false, nil
}

// InstallRoute installs the first version of route as Prepare and InstallPrepared do. If that is an
// intermediate version, the program just installed then continues the update to the chosen release, and
// InstallRoute waits for it. It returns no error only once the chosen release is installed and its
// transition step succeeded. Where Result.Updated is true, Result.Latest is the version known to be installed
// last.
//
// A version whose transition step succeeded is never taken back when a later step fails: the update ends
// with a *TransitionPendingError or a *ContinuationError, and a new update goes on from there.
func (c *Client) InstallRoute(ctx context.Context, route *Route) (Result, error) {
	if _, err := c.validate(); err != nil {
		return Result{}, err
	}
	if route == nil || len(route.versions) == 0 || route.current != c.CurrentVersion ||
		len(route.versions) > 1 && len(c.ContinueArgs) == 0 {
		return Result{}, errors.New("the route was not made by this client")
	}
	target := route.versions[len(route.versions)-1]
	// A release without an oldest direct version takes over any earlier state, also an incomplete one.
	if route.bounded && c.TransitionPending != nil {
		pending, err := c.TransitionPending(ctx)
		if err != nil {
			return Result{}, fmt.Errorf("check for a pending transition: %w", err)
		}
		if pending {
			return Result{}, &TransitionPendingError{c.CurrentVersion, target}
		}
	}
	prepared, err := c.Prepare(ctx, route.first)
	if err != nil {
		return Result{}, err
	}
	result, err := c.InstallPrepared(ctx, prepared)
	if err != nil || len(route.versions) == 1 {
		return result, err
	}
	return c.continueUpdate(ctx, result, target)
}
