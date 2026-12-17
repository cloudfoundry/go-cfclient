package client_test

import (
	"testing"
	"time"

	"github.com/cloudfoundry/go-cfclient/v3/client"
	"github.com/stretchr/testify/require"
)

var CustomStagingErr = "StagingError - Staging error: Start command not specified"

func TestNewPollingOptions(t *testing.T) {
	opts := client.NewPollingOptions()
	require.Equal(t, "FAILED", opts.FailedState)
	require.Equal(t, time.Minute*5, opts.Timeout)
	require.Equal(t, time.Second, opts.CheckInterval)
}

func TestPollForStateOrTimeout(t *testing.T) {
	noWaitOpts := client.NewPollingOptions()
	noWaitOpts.Timeout = time.Second
	noWaitOpts.CheckInterval = time.Millisecond

	failedFn := func() (string, string, error) {
		return "FAILED", CustomStagingErr, nil
	}
	successFn := func() (string, string, error) {
		return "SUCCESS", "", nil
	}
	timeoutFn := func() (string, string, error) {
		return "PROCESSING", "", nil
	}

	err := client.PollForStateOrTimeout(failedFn, "NOPE", noWaitOpts)
	require.Error(t, err)
	require.Equal(t, "received state FAILED while waiting for async process: "+CustomStagingErr, err.Error())

	err = client.PollForStateOrTimeout(successFn, "SUCCESS", noWaitOpts)
	require.NoError(t, err)

	err = client.PollForStateOrTimeout(timeoutFn, "SUCCESS", noWaitOpts)
	require.Equal(t, client.ErrAsyncProcessTimeout, err)
}
