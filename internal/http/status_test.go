package http_test

import (
	"net/http"
	"testing"

	cfhttp "github.com/cloudfoundry/go-cfclient/v3/internal/http"
	"github.com/stretchr/testify/require"
)

func TestStatus(t *testing.T) {
	require.True(t, cfhttp.IsStatusIn(http.StatusOK, http.StatusAccepted, http.StatusOK))
	require.True(t, cfhttp.IsStatusIn(http.StatusAccepted, http.StatusAccepted, http.StatusOK))
	require.False(t, cfhttp.IsStatusIn(http.StatusNoContent, http.StatusAccepted, http.StatusOK))

	require.True(t, cfhttp.IsResponseRedirect(http.StatusMovedPermanently))
	require.False(t, cfhttp.IsResponseRedirect(http.StatusNoContent))

	require.True(t, cfhttp.IsStatusSuccess(http.StatusNoContent))
	require.True(t, cfhttp.IsStatusSuccess(http.StatusTemporaryRedirect))
	require.False(t, cfhttp.IsStatusSuccess(http.StatusInternalServerError))

}
