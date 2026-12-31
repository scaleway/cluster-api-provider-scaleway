package client

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/scaleway/scaleway-sdk-go/scw"
)

func TestIsForbiddenError(t *testing.T) {
	type args struct {
		err error
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "forbidden error",
			args: args{
				err: &scw.ResponseError{StatusCode: http.StatusForbidden},
			},
			want: true,
		},
		{
			name: "not a forbidden error",
			args: args{
				err: &scw.InvalidArgumentsError{},
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsForbiddenError(tt.args.err); got != tt.want {
				t.Errorf("IsForbiddenError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsNotFoundError(t *testing.T) {
	type args struct {
		err error
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "wrapped ErrNoItemFound is a NotFound error",
			args: args{
				err: fmt.Errorf("%w: no apple found", ErrNoItemFound),
			},
			want: true,
		},
		{
			name: "scaleway NotFound error",
			args: args{
				err: &scw.ResourceNotFoundError{},
			},
			want: true,
		},
		{
			name: "not a NotFound error",
			args: args{
				err: &scw.InvalidArgumentsError{},
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNotFoundError(tt.args.err); got != tt.want {
				t.Errorf("IsNotFoundError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsZoneNotServedError(t *testing.T) {
	zoneErr := newZoneNotServedError("zone %s is not served by the product API", "xx-xxx-1")

	tests := []struct {
		name    string
		err     error
		want    bool
		wantMsg string
	}{
		{
			name:    "zone not served error",
			err:     zoneErr,
			want:    true,
			wantMsg: "zone xx-xxx-1 is not served by the product API",
		},
		{
			name:    "wrapped zone not served error",
			err:     fmt.Errorf("failed to find server: %w", zoneErr),
			want:    true,
			wantMsg: "failed to find server: zone xx-xxx-1 is not served by the product API",
		},
		{
			name:    "other error",
			err:     ErrNoItemFound,
			want:    false,
			wantMsg: ErrNoItemFound.Error(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsZoneNotServedError(tt.err); got != tt.want {
				t.Errorf("IsZoneNotServedError() = %v, want %v", got, tt.want)
			}
			if got := tt.err.Error(); got != tt.wantMsg {
				t.Errorf("Error() = %q, want %q", got, tt.wantMsg)
			}
		})
	}
}

func TestIsPreconditionFailedError(t *testing.T) {
	type args struct {
		err error
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "scaleway PreconditionFailed error",
			args: args{
				err: &scw.PreconditionFailedError{},
			},
			want: true,
		},
		{
			name: "not a PreconditionFailed error",
			args: args{
				err: &scw.InvalidArgumentsError{},
			},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsPreconditionFailedError(tt.args.err); got != tt.want {
				t.Errorf("IsPreconditionFailedError() = %v, want %v", got, tt.want)
			}
		})
	}
}
