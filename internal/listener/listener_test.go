package listener

import "testing"

func TestBindHost(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "wildcard star", in: "*:7000", want: "0.0.0.0"},
		{name: "ipv4 local", in: "127.0.0.1:7265", want: "127.0.0.1"},
		{name: "ipv4 any", in: "0.0.0.0:3000", want: "0.0.0.0"},
		{name: "ipv6 any", in: ":::3000", want: "::"},
		{name: "ipv6 loopback", in: "::1:3000", want: "::1"},
		{name: "bracket ipv6", in: "[::1]:3000", want: "::1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Listener{LocalAddr: tt.in}.BindHost()
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
