package directory

import "testing"

func TestSelfReportsOpenLDAP(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{name: "vendor name", values: []string{"OpenLDAP Foundation"}, want: true},
		{name: "vendor version", values: []string{"", "OpenLDAP 2.6.8"}, want: true},
		{name: "case insensitive", values: []string{"openldap"}, want: true},
		{name: "different server", values: []string{"389 Project", "2.4"}},
		{name: "not reported"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := selfReportsOpenLDAP(test.values...); got != test.want {
				t.Fatalf("selfReportsOpenLDAP(%q) = %t, want %t", test.values, got, test.want)
			}
		})
	}
}
