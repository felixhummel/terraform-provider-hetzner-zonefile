package zonetext

import "testing"

// handwritten is the README-style zonefile a user would write.
const handwritten = `$ORIGIN example.com.
$TTL 600
; SOA record
@	IN	SOA	hydrogen.ns.hetzner.com. dns.hetzner.com. 2022051906 86400 10800 3600000 3600
; NS records
@	IN	NS	helium.ns.hetzner.de.
@	IN	NS	hydrogen.ns.hetzner.com.
; A records
www	IN	A	127.0.0.1
@	IN	A	127.0.0.1
mail	300	IN	A	10.0.0.1
@	IN	TXT	"v=spf1 -all"
`

// exportStyle is the same zone the way Hetzner would export it: explicit
// FQDNs and TTLs, sorted, comments stripped, SOA serial bumped.
const exportStyle = `$ORIGIN example.com.
example.com. 600 IN SOA hydrogen.ns.hetzner.com. dns.hetzner.com. 2026071501 86400 10800 3600000 3600
example.com. 600 IN NS helium.ns.hetzner.de.
example.com. 600 IN NS hydrogen.ns.hetzner.com.
example.com. 600 IN A 127.0.0.1
example.com. 600 IN TXT "v=spf1 -all"
mail.example.com. 300 IN A 10.0.0.1
www.example.com. 600 IN A 127.0.0.1
`

func TestEqual(t *testing.T) {
	tests := []struct {
		name           string
		a, b           string
		fallbackOrigin string
		want           bool
		wantErr        bool
	}{
		{
			name: "formatting and SOA serial differences are equal",
			a:    handwritten, b: exportStyle,
			want: true,
		},
		{
			name: "case differences in names are equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nWWW IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			want: true,
		},
		{
			name: "changed record value is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.2\n",
			want: false,
		},
		{
			name: "changed TTL is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 300\nwww IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "extra record is not equal",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\nftp IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "duplicate record count matters",
			a:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\nwww IN A 127.0.0.2\n",
			b:    "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			want: false,
		},
		{
			name: "TXT data case is significant",
			a:    "$ORIGIN example.com.\n$TTL 600\n@ IN TXT \"CaseSensitive\"\n",
			b:    "$ORIGIN example.com.\n$TTL 600\n@ IN TXT \"casesensitive\"\n",
			want: false,
		},
		{
			name:           "missing $ORIGIN uses the fallback",
			a:              "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			b:              "www.example.com. 600 IN A 127.0.0.1\n",
			fallbackOrigin: "example.com",
			want:           true,
		},
		{
			name:    "missing $ORIGIN without fallback errors",
			a:       "www.example.com. 600 IN A 127.0.0.1\n",
			b:       "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			wantErr: true,
		},
		{
			name:    "garbage errors",
			a:       "$ORIGIN example.com.\nthis is not a zonefile\n",
			b:       "$ORIGIN example.com.\n$TTL 600\nwww IN A 127.0.0.1\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Equal(tt.a, tt.b, tt.fallbackOrigin)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Equal() = %v, want %v", got, tt.want)
			}
		})
	}
}
