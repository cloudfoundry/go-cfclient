package operation

import (
	"context"
	"fmt"
	"time"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/cloudfoundry/go-cfclient/v3/resource"
)

const (
	AppRestageStagingTimeoutMinutesDefault = 15
)

// AppRestageOperation orchestrates restaging an existing CF app by rebuilding its
// droplet from the app's most recent ready package.
type AppRestageOperation struct {
	client        *client.Client
	timeout       uint
	checkInterval uint
}

// NewAppRestageOperation creates a new AppRestageOperation
func NewAppRestageOperation(c *client.Client) *AppRestageOperation {
	return &AppRestageOperation{client: c}
}

// WithTimeout sets the staging timeout in minutes and the polling check interval in seconds.
func (r *AppRestageOperation) WithTimeout(timeout uint, checkInterval uint) {
	r.timeout = timeout
	r.checkInterval = checkInterval
}

// Restage rebuilds the app's droplet from its most recent ready package following the
// CF v3 restage flow: find newest package → stage → stop → assign droplet → start.
// The app must have at least one package in the READY state.
func (r *AppRestageOperation) Restage(ctx context.Context, appGUID string) (*resource.App, error) {
	pkgOpts := client.NewPackageListOptions()
	pkgOpts.AppGUIDs.EqualTo(appGUID)
	pkgOpts.States.EqualTo(string(resource.PackageStateReady))
	pkgOpts.OrderBy = "-created_at"
	pkg, err := r.client.Packages.First(ctx, pkgOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to find a ready package for app %s: %w", appGUID, err)
	}

	build, err := r.client.Builds.Create(ctx, resource.NewBuildCreate(pkg.GUID))
	if err != nil {
		return nil, fmt.Errorf("failed to create build for app %s: %w", appGUID, err)
	}

	err = r.client.Builds.PollStaged(ctx, build.GUID, r.pollingOptions())
	if err != nil {
		return nil, fmt.Errorf("build staging failed for app %s: %w", appGUID, err)
	}

	// Fetch the final build to get the exact droplet GUID it produced.
	// Validate before stopping the app so a missing GUID never leaves the app stranded.
	stagedBuild, err := r.client.Builds.Get(ctx, build.GUID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch staged build for app %s: %w", appGUID, err)
	}
	if stagedBuild.Droplet == nil || stagedBuild.Droplet.GUID == "" {
		return nil, fmt.Errorf("staged build for app %s has no droplet GUID", appGUID)
	}

	_, err = r.client.Applications.Stop(ctx, appGUID)
	if err != nil {
		return nil, fmt.Errorf("failed to stop app %s: %w", appGUID, err)
	}

	_, err = r.client.Droplets.SetCurrentAssociationForApp(ctx, appGUID, stagedBuild.Droplet.GUID)
	if err != nil {
		return nil, fmt.Errorf("failed to set current droplet for app %s: %w", appGUID, err)
	}

	return r.client.Applications.Start(ctx, appGUID)
}

func (r *AppRestageOperation) pollingOptions() *client.PollingOptions {
	opts := client.NewPollingOptions()
	if r.timeout > 0 {
		opts.Timeout = time.Duration(r.timeout) * time.Minute
	} else {
		opts.Timeout = time.Duration(AppRestageStagingTimeoutMinutesDefault) * time.Minute
	}
	if r.checkInterval > 0 {
		opts.CheckInterval = time.Duration(r.checkInterval) * time.Second
	}
	return opts
}
