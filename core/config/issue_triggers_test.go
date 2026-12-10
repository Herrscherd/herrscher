package config

import (
	"errors"
	"testing"
	"time"
)

func TestIssueTriggerPeriodDefaultsAndBounds(t *testing.T) {
	period, err := (IssueTriggerConfig{}).PollPeriod()
	if err != nil || period != DefaultIssuePeriod {
		t.Fatalf("default period = %v, %v; want %v", period, err, DefaultIssuePeriod)
	}
	if _, err := (IssueTriggerConfig{Period: "30s"}).PollPeriod(); !errors.Is(err, ErrIssueTriggerPeriod) {
		t.Fatalf("period 30s error = %v, want ErrIssueTriggerPeriod", err)
	}
	if period, err := (IssueTriggerConfig{Period: "2m"}).PollPeriod(); err != nil || period != 2*time.Minute {
		t.Fatalf("period 2m = %v, %v", period, err)
	}
}

func TestOnlyTheRefusedIssueTriggersAreDropped(t *testing.T) {
	cases := map[string]struct {
		triggers map[string]IssueTriggerConfig
		want     error
	}{
		"no repository form":   {map[string]IssueTriggerConfig{"herrscher": {Labels: []string{"ready"}}}, ErrIssueTriggerRepo},
		"no label or mention":  {map[string]IssueTriggerConfig{"forge.example.test/a/b": {}}, ErrIssueTriggerEmpty},
		"blank label":          {map[string]IssueTriggerConfig{"forge.example.test/a/b": {Labels: []string{"  "}}}, ErrIssueTriggerLabel},
		"bad mention":          {map[string]IssueTriggerConfig{"forge.example.test/a/b": {Mentions: []string{"not a login"}}}, ErrIssueTriggerMention},
		"short period":         {map[string]IssueTriggerConfig{"forge.example.test/a/b": {Labels: []string{"ready"}, Period: "5s"}}, ErrIssueTriggerPeriod},
		"valid":                {map[string]IssueTriggerConfig{"forge.example.test/a/b": {Labels: []string{"ready"}, Mentions: []string{"alice"}}}, nil},
		"absent means nothing": {nil, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := Config{IssueTriggers: withAValidTrigger(tc.triggers)}
			ignored := repairIssueTriggers(&cfg)
			if _, stays := cfg.IssueTriggers["forge.example.test/kept/repo"]; !stays {
				t.Fatalf("the valid trigger was dropped: %+v", cfg.IssueTriggers)
			}
			if tc.want == nil && len(ignored) != 0 {
				t.Fatalf("ignored = %+v, want none", ignored)
			}
			if tc.want != nil && (len(ignored) != 1 || !errors.Is(ignored[0].Reason, tc.want) || len(cfg.IssueTriggers) != 1) {
				t.Fatalf("ignored = %+v, triggers %+v, want only the refused trigger dropped for %v", ignored, cfg.IssueTriggers, tc.want)
			}
		})
	}
}

func withAValidTrigger(triggers map[string]IssueTriggerConfig) map[string]IssueTriggerConfig {
	all := map[string]IssueTriggerConfig{"forge.example.test/kept/repo": {Labels: []string{"ready"}}}
	for repo, trigger := range triggers {
		all[repo] = trigger
	}
	return all
}
