package zonetext

import (
	"strings"
	"testing"
)

func TestOrigin(t *testing.T) {
	tests := []struct {
		name     string
		zonefile string
		want     string
		wantErr  string // substring of the expected error, empty means success
	}{
		{
			name:     "basic",
			zonefile: "$ORIGIN example.com.\n$TTL 600\n@ IN A 127.0.0.1\n",
			want:     "example.com",
		},
		{
			name:     "lowercase directive",
			zonefile: "$origin example.com.\n",
			want:     "example.com",
		},
		{
			name:     "uppercase name is lowered",
			zonefile: "$ORIGIN EXAMPLE.COM.\n",
			want:     "example.com",
		},
		{
			name:     "no trailing dot",
			zonefile: "$ORIGIN example.com\n",
			want:     "example.com",
		},
		{
			name:     "trailing comment",
			zonefile: "$ORIGIN example.com. ; the zone\n",
			want:     "example.com",
		},
		{
			name:     "directive after records",
			zonefile: "www.example.com. 600 IN A 127.0.0.1\n$ORIGIN example.com.\n",
			want:     "example.com",
		},
		{
			name:     "indented directive",
			zonefile: "  $ORIGIN example.com.\n",
			want:     "example.com",
		},
		{
			name:     "missing directive",
			zonefile: "@ IN A 127.0.0.1\n",
			wantErr:  "$ORIGIN",
		},
		{
			name:     "empty input",
			zonefile: "",
			wantErr:  "$ORIGIN",
		},
		{
			name:     "bare directive without name",
			zonefile: "$ORIGIN\n",
			wantErr:  "malformed",
		},
		{
			name:     "directive with two names",
			zonefile: "$ORIGIN example.com. example.org.\n",
			wantErr:  "malformed",
		},
		{
			name:     "root zone",
			zonefile: "$ORIGIN .\n",
			wantErr:  "root zone",
		},
		{
			name:     "ORIGINAL is not a directive",
			zonefile: "$ORIGINAL example.com.\n",
			wantErr:  "$ORIGIN",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Origin(tt.zonefile)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got name %q", tt.wantErr, got)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %q", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
