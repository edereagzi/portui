package listener

import "testing"

func TestAddressJoinsBindAddressAndPort(t *testing.T) {
	tests := []struct {
		bind string
		want string
	}{
		{bind: "127.0.0.1", want: "127.0.0.1:3000"},
		{bind: "0.0.0.0", want: "0.0.0.0:3000"},
		{bind: "::", want: "[::]:3000"},
		{bind: "::1", want: "[::1]:3000"},
		{bind: "fe80::1%lo0", want: "[fe80::1%lo0]:3000"},
	}

	for _, tt := range tests {
		t.Run(tt.bind, func(t *testing.T) {
			got := Listener{BindAddress: tt.bind, Port: 3000}.Address()
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
