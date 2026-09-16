package adapter

import (
	"context"
	"errors"
	"testing"
)

func TestRoutingPick(t *testing.T) {
	tests := []struct {
		name       string
		routing    Routing
		wantTarget Target
		wantErr    bool
	}{
		{
			name:       "local by default",
			routing:    Routing{UseServer: true, HasServer: true, HasClient: true},
			wantTarget: TargetServer,
		},
		{
			name:       "remote by default",
			routing:    Routing{UseServer: false, HasServer: true, HasClient: true},
			wantTarget: TargetClient,
		},
		{
			name:       "falls back to remote when no server",
			routing:    Routing{UseServer: true, HasClient: true},
			wantTarget: TargetClient,
		},
		{
			name:       "falls back to local when no client",
			routing:    Routing{UseServer: false, HasServer: true},
			wantTarget: TargetServer,
		},
		{
			name:    "no target at all",
			routing: Routing{UseServer: true},
			wantErr: true,
		},
		{
			name: "route overrides the default",
			routing: Routing{
				UseServer: true,
				HasServer: true,
				HasClient: true,
				Route: func(context.Context, string) (bool, bool) {
					return false, true
				},
			},
			wantTarget: TargetClient,
		},
		{
			name: "route that declines keeps the default",
			routing: Routing{
				UseServer: true,
				HasServer: true,
				HasClient: true,
				Route: func(context.Context, string) (bool, bool) {
					return false, false
				},
			},
			wantTarget: TargetServer,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			target, err := tc.routing.Pick(t.Context(), "/pkg.Service/Method")
			if tc.wantErr {
				if !errors.Is(err, ErrNoTarget) {
					t.Fatalf("Pick: got %v, want ErrNoTarget", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Pick: %v", err)
			}
			if target != tc.wantTarget {
				t.Fatalf("Pick: got %v, want %v", target, tc.wantTarget)
			}
		})
	}
}

func TestRoutingPassesFullMethodToRoute(t *testing.T) {
	var got string
	routing := Routing{
		UseServer: true,
		HasServer: true,
		Route: func(_ context.Context, fullMethod string) (bool, bool) {
			got = fullMethod
			return true, true
		},
	}
	if _, err := routing.Pick(t.Context(), "/pkg.Service/Method"); err != nil {
		t.Fatalf("Pick: %v", err)
	}
	if want := "/pkg.Service/Method"; got != want {
		t.Fatalf("route saw %q, want %q", got, want)
	}
}
