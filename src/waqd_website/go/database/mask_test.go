package database

import "testing"

func TestMaskDSN(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "postgres with password",
			dsn:  "postgres://postgres:HCwf9rQiDlRrwxU4drGTPqvKmKgwEynkNWljbFLWlrY=@waqd-postgres-staging:5432/waqd_userdata?sslmode=disable",
			want: "postgres://postgres:****@waqd-postgres-staging:5432/waqd_userdata?sslmode=disable",
		},
		{
			name: "postgres without password",
			dsn:  "postgres://postgres@waqd-postgres-staging:5432/waqd_userdata",
			want: "postgres://postgres@waqd-postgres-staging:5432/waqd_userdata",
		},
		{
			name: "sqlite dsn unchanged",
			dsn:  "./waqd_userdata.db?_foreign_keys=on",
			want: "./waqd_userdata.db?_foreign_keys=on",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MaskDSN(tt.dsn); got != tt.want {
				t.Errorf("MaskDSN() = %q, want %q", got, tt.want)
			}
		})
	}
}
