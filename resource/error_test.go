package resource_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cloudfoundry/go-cfclient/v3/resource"
)

func TestIsSpaceNotFoundError(t *testing.T) {
	tests := []struct {
		name string
		error
		want bool
	}{
		{"std/errors error", errors.New("is not"), false},
		{"unwrapped CloudFoundry error", resource.CloudFoundryError{
			Code: 40004,
		}, true},
		{"std wrapped CloudFoundry error", fmt.Errorf("%w", resource.CloudFoundryError{
			Code: 40004,
		}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resource.IsSpaceNotFoundError(tt.error)
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
