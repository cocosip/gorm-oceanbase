package oceanbase

import (
	"database/sql"
	"errors"
	"testing"

	ob "github.com/cocosip/go-oceanbase"
)

func TestParseCompatibilityMode(t *testing.T) {
	cases := []struct {
		name  string
		value sql.NullString
		want  ob.CompatibilityMode
		fails bool
	}{
		{name: "mysql", value: sql.NullString{String: "MYSQL", Valid: true}, want: ob.CompatibilityModeMySQL},
		{name: "oracle lower", value: sql.NullString{String: "oracle", Valid: true}, want: ob.CompatibilityModeOracle},
		{name: "padded", value: sql.NullString{String: " MySQL ", Valid: true}, want: ob.CompatibilityModeMySQL},
		{name: "null", value: sql.NullString{}, fails: true},
		{name: "empty", value: sql.NullString{String: "", Valid: true}, fails: true},
		{name: "unknown", value: sql.NullString{String: "PG", Valid: true}, fails: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseCompatibilityMode(tc.value)
			if tc.fails {
				if !errors.Is(err, ErrInvalidConfiguration) {
					t.Fatalf("err = %v, want ErrInvalidConfiguration", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			if got != tc.want {
				t.Fatalf("mode = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestProbeConfigForDSNUsesAutoMode(t *testing.T) {
	d := &Dialector{Config: &Config{DSN: testDSNModeMySQL}}
	cfg, err := d.probeConfig()
	if err != nil {
		t.Fatalf("probeConfig: %v", err)
	}
	if cfg.CompatibilityMode != ob.CompatibilityModeAuto {
		t.Fatalf("probe mode = %v, want ModeAuto", cfg.CompatibilityMode)
	}
	if !cfg.Session.ParseTime {
		t.Fatal("probe must enable ParseTime")
	}
	if cfg.User != "u" || cfg.Database != "db" {
		t.Fatalf("probe config lost DSN fields: user=%q db=%q", cfg.User, cfg.Database)
	}
}

func TestProbeConfigDoesNotMutateCallerDSNConfig(t *testing.T) {
	original := ob.Config{Addr: testAddr, User: "u", CompatibilityMode: ob.CompatibilityModeAuto}
	d := &Dialector{Config: &Config{DSNConfig: &original}}
	if _, err := d.probeConfig(); err != nil {
		t.Fatalf("probeConfig: %v", err)
	}
	if original.Session.ParseTime {
		t.Fatal("probeConfig must copy the caller config")
	}
}

func TestResolveModePrecedence(t *testing.T) {
	cases := []struct {
		name        string
		topMode     ob.CompatibilityMode
		dsnMode     ob.CompatibilityMode
		dsnExplicit bool
		viaConfig   bool
		want        ob.CompatibilityMode
	}{
		{name: "default mysql", want: ob.CompatibilityModeMySQL},
		{name: "top overrides dsn", topMode: ob.CompatibilityModeOracle, dsnMode: ob.CompatibilityModeMySQL, dsnExplicit: true, want: ob.CompatibilityModeOracle},
		{name: "dsn explicit wins over default", dsnMode: ob.CompatibilityModeOracle, dsnExplicit: true, want: ob.CompatibilityModeOracle},
		{name: "dsnconfig non-zero", dsnMode: ob.CompatibilityModeOracle, viaConfig: true, want: ob.CompatibilityModeOracle},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &Dialector{Config: &Config{Mode: tc.topMode}}
			if tc.viaConfig {
				d.DSNConfig = &ob.Config{CompatibilityMode: tc.dsnMode}
			}
			got, err := d.resolveMode(ob.Config{CompatibilityMode: tc.dsnMode}, tc.dsnExplicit)
			if err != nil {
				t.Fatalf("resolveMode: %v", err)
			}
			if got != tc.want {
				t.Fatalf("mode = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveModeRejectsUnknownMode(t *testing.T) {
	d := &Dialector{Config: &Config{Mode: ob.CompatibilityMode(99)}}
	if _, err := d.resolveMode(ob.Config{}, false); !errors.Is(err, ErrInvalidConfiguration) {
		t.Fatalf("err = %v, want ErrInvalidConfiguration", err)
	}
}
