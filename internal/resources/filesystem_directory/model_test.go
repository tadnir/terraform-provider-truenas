// Copyright TrueNAS 2026
// SPDX-License-Identifier: MPL-2.0

package filesystem_directory

import (
	"reflect"
	"testing"

	"github.com/truenas/terraform-provider-truenas/internal/normalize"
)

func TestMkdirParams(t *testing.T) {
	cases := []struct {
		name string
		mode normalize.OctalMode
		want map[string]any
	}{
		{"unset keeps the inherited ACL", normalize.NewOctalModeNull(),
			map[string]any{"path": "/mnt/tank/data/example", "options": map[string]any{"mode": "755", "raise_chmod_error": false}}},
		{"unknown counts as unset", normalize.NewOctalModeUnknown(),
			map[string]any{"path": "/mnt/tank/data/example", "options": map[string]any{"mode": "755", "raise_chmod_error": false}}},
		{"four digits", normalize.NewOctalModeValue("0750"),
			map[string]any{"path": "/mnt/tank/data/example", "options": map[string]any{"mode": "750", "raise_chmod_error": true}}},
		{"three digits", normalize.NewOctalModeValue("700"),
			map[string]any{"path": "/mnt/tank/data/example", "options": map[string]any{"mode": "700", "raise_chmod_error": true}}},
		{"setgid", normalize.NewOctalModeValue("2775"),
			map[string]any{"path": "/mnt/tank/data/example", "options": map[string]any{"mode": "2775", "raise_chmod_error": true}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := mkdirParams("/mnt/tank/data/example", c.mode)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
	if _, err := mkdirParams("/mnt/tank/x", normalize.NewOctalModeValue("789")); err == nil {
		t.Error("an invalid mode should fail")
	}
}

func TestModeFromStat(t *testing.T) {
	const dir = 0o040000
	cases := []struct {
		current normalize.OctalMode
		st      int64
		want    string
	}{
		{normalize.NewOctalModeNull(), dir | 0o755, "0755"},
		{normalize.NewOctalModeValue("755"), dir | 0o755, "755"},
		{normalize.NewOctalModeValue("0750"), dir | 0o755, "0755"},
		{normalize.NewOctalModeUnknown(), dir | 0o2770, "2770"},
	}
	for _, c := range cases {
		if got := modeFromStat(c.current, c.st).ValueString(); got != c.want {
			t.Errorf("modeFromStat(%v, %o) = %q, want %q", c.current, c.st, got, c.want)
		}
	}
}

func TestPathRegexp(t *testing.T) {
	for p, ok := range map[string]bool{
		"/mnt/tank/data/example": true,
		"/mnt/tank/a":            true,
		"/mnt/tank":              false,
		"/mnt/tank/":             false,
		"/mnt/tank/a/":           false,
		"/root/a":                false,
		"mnt/tank/a":             false,
	} {
		if got := pathRegexp.MatchString(p); got != ok {
			t.Errorf("%s: match %v, want %v", p, got, ok)
		}
	}
}
