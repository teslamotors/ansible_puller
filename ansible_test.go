package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestHostnameLookup(t *testing.T) {
	targets, err := CreateAnsibleTargetsList()
	assert.Nil(t, err)

	hostname, err := os.Hostname()
	assert.Nil(t, err)

	assert.GreaterOrEqual(t, len(targets), 2, "should have at least hostname and ip, so 2")
	assert.Contains(t, targets, hostname, "hostname should be in the list")

	var found bool
	for _, item := range targets {
		matched, err := regexp.MatchString(`\d+\.\d+\.\d+.\d+`, item)
		if err != nil {
			continue
		}

		found = found || matched
	}
	assert.True(t, found, "one of the targets should be an ip address")
}

func TestParsePlayRecap(t *testing.T) {
	target := `testhostname`
	var ansibleOutput AnsibleRunOutput
	ansibleOutput.CommandOutput.Stdout = `
		PLAY RECAP *********************************************************************
		testhostname                  : ok=120  changed=5    unreachable=1    failed=2    skipped=184  rescued=3    ignored=4
		testhostname2                  : ok=125  changed=3    unreachable=2    failed=5    skipped=183  rescued=1    ignored=2
	`

	ansibleOutput, err := parsePlayRecap(ansibleOutput)
	assert.Nil(t, err)

	expectedStats := map[string]AnsibleNodeStatus{
		"testhostname": {
			Ok:          120,
			Changed:     5,
			Unreachable: 1,
			Failures:    2,
			Skipped:     184,
		},
		"testhostname2": {
			Ok:          125,
			Changed:     3,
			Unreachable: 2,
			Failures:    5,
			Skipped:     183,
		},
	}

	assert.Contains(t, ansibleOutput.Stats, target, "testhostname should be a key in the Stats map")
	assert.Empty(t, cmp.Diff(expectedStats, ansibleOutput.Stats))
}

func TestParsePlayRecapFailed(t *testing.T) {
	var ansibleOutput AnsibleRunOutput
	ansibleOutput.CommandOutput.Stdout = `
		PLAY RECAP *********************************************************************
		testhostname                  : ok:120  changed:5    unreachable:1    failed:2    skipped:184  rescued:3    ignored:4
	`

	ansibleOutput, err := parsePlayRecap(ansibleOutput)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "recap line doesn't match the expected format")
}

func TestParseAnsibleRunStatsWithTimerFooter(t *testing.T) {
	const timer = "Playbook run took 0 days, 0 hours, 0 minutes, 10 seconds"
	const jsonStats = `{"stats":{"foo.bar.com":{"ok":3,"changed":0,"unreachable":0,"failures":0,"skipped":0}}}`
	const recapStats = "PLAY RECAP *********************************************************************\nfoo.bar.com : ok=3 changed=0 unreachable=0 failed=0 skipped=0 rescued=0 ignored=0\n"
	previousDebug := viper.GetBool("debug")
	t.Cleanup(func() { viper.Set("debug", previousDebug) })
	for _, mode := range []struct {
		name   string
		debug  bool
		output string
	}{
		{"json", false, jsonStats}, {"recap", true, recapStats},
	} {
		t.Run(mode.name, func(t *testing.T) {
			viper.Set("debug", mode.debug)
			for _, suffix := range []string{"", "\n" + timer, "\n" + timer + "\n\n  ", "\r\n" + timer + "\r\n", "\nPlaybook run took 12 days, 13 hours, 14 minutes, 15 seconds\n"} {
				t.Run(fmt.Sprintf("suffix_%q", suffix), func(t *testing.T) {
					var input AnsibleRunOutput
					input.CommandOutput.Stdout = mode.output + suffix
					got, err := parseAnsibleRunStats(input)
					assert.NoError(t, err)
					assert.Equal(t, map[string]AnsibleNodeStatus{"foo.bar.com": {Ok: 3}}, got.Stats)
					assert.Equal(t, input.CommandOutput, got.CommandOutput, "parsing must preserve the original output")
				})
			}
			for name, suffix := range map[string]string{
				"unrelated final line":              "\nnot a timer summary",
				"timer not final":                   "\n" + timer + "\nother output",
				"duplicate footer":                  "\n" + timer + "\n" + timer,
				"message containing footer":         "\nmessage: " + timer,
				"malformed timer":                   "\nPlaybook run took unknown seconds",
				"unrelated line before final timer": "\nother output\n" + timer,
			} {
				t.Run(name, func(t *testing.T) {
					var input AnsibleRunOutput
					input.CommandOutput.Stdout = mode.output + suffix
					_, err := parseAnsibleRunStats(input)
					assert.Error(t, err)
				})
			}
			t.Run("malformed document with footer", func(t *testing.T) {
				var input AnsibleRunOutput
				input.CommandOutput.Stdout = strings.Replace(mode.output, "ok", "broken", 1) + "\n" + timer
				if !mode.debug {
					input.CommandOutput.Stdout = "{invalid JSON}\n" + timer
				}
				_, err := parseAnsibleRunStats(input)
				assert.Error(t, err)
			})
		})
	}
	t.Run("JSON message containing timer text", func(t *testing.T) {
		viper.Set("debug", false)
		var input AnsibleRunOutput
		input.CommandOutput.Stdout = `{"message":"` + timer + `","stats":{"foo.bar.com":{"ok":3}}}`
		got, err := parseAnsibleRunStats(input)
		assert.NoError(t, err)
		assert.Equal(t, 3, got.Stats["foo.bar.com"].Ok)
	})
}
