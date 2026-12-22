package host

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApplySettingsDeclaresAnEphemeralHostWithItsPrice(t *testing.T) {
	var host state.Host
	in := contracts.Input{Args: map[string]string{paramEphemeral: "true", paramHourlyPrice: "0.0104", paramCurrency: "EUR", paramStartAt: "2026-12-22T09:00:00Z"}}
	if err := applySettings(&host, in); err != nil {
		t.Fatal(err)
	}
	if !host.Ephemeral || host.HourlyPrice == nil || host.HourlyPrice.Amount != "0.0104" || host.HourlyPrice.Currency != "EUR" {
		t.Fatalf("the ephemeral flag and the exact price must be read, got %+v %+v", host.Ephemeral, host.HourlyPrice)
	}
	want := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	if host.StartAt == nil || !host.StartAt.Equal(want) {
		t.Fatalf("the start time must be read as an instant, got %v", host.StartAt)
	}
}

func TestApplySettingsRefusesAPriceOnAFixedHost(t *testing.T) {
	var host state.Host
	err := applySettings(&host, contracts.Input{Args: map[string]string{paramHourlyPrice: "1.5", paramCurrency: "EUR"}})
	if !errors.Is(err, errEphemeralNeeded) {
		t.Fatalf("a price on a host that is not ephemeral must be refused, got %v", err)
	}
}

func TestApplySettingsRefusesAStartTimeOnAFixedHost(t *testing.T) {
	var host state.Host
	err := applySettings(&host, contracts.Input{Args: map[string]string{paramStartAt: "2026-12-22T09:00:00Z"}})
	if !errors.Is(err, errEphemeralNeeded) {
		t.Fatalf("a start time on a host that is not ephemeral must be refused, got %v", err)
	}
}

func TestApplySettingsRefusesAnInvalidPriceOrCurrency(t *testing.T) {
	cases := map[string]map[string]string{
		"scientific amount":  {paramEphemeral: "true", paramHourlyPrice: "1e3", paramCurrency: "EUR"},
		"comma amount":       {paramEphemeral: "true", paramHourlyPrice: "1,5", paramCurrency: "EUR"},
		"lowercase currency": {paramEphemeral: "true", paramHourlyPrice: "1.5", paramCurrency: "eur"},
		"currency alone":     {paramEphemeral: "true", paramCurrency: "EUR"},
	}
	for name, args := range cases {
		var host state.Host
		if err := applySettings(&host, contracts.Input{Args: args}); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
}

func TestApplySettingsRefusesABadEphemeralFlagAndStartTime(t *testing.T) {
	cases := map[string]map[string]string{
		"flag yes":         {paramEphemeral: "yes"},
		"time not RFC3339": {paramEphemeral: "true", paramStartAt: "22/12/2026 09h"},
	}
	for name, args := range cases {
		var host state.Host
		if err := applySettings(&host, contracts.Input{Args: args}); err == nil {
			t.Fatalf("%s must be refused", name)
		}
	}
}

func TestApplySettingsEmptyAmountClearsThePrice(t *testing.T) {
	host := state.Host{Ephemeral: true, HourlyPrice: &state.Price{Amount: "2", Currency: "EUR"}}
	if err := applySettings(&host, contracts.Input{Args: map[string]string{paramHourlyPrice: ""}}); err != nil {
		t.Fatal(err)
	}
	if host.HourlyPrice != nil {
		t.Fatalf("an empty amount must clear the price, got %+v", host.HourlyPrice)
	}
}

func TestApplySettingsCurrencyAloneKeepsTheAmount(t *testing.T) {
	host := state.Host{Ephemeral: true, HourlyPrice: &state.Price{Amount: "2", Currency: "EUR"}}
	if err := applySettings(&host, contracts.Input{Args: map[string]string{paramCurrency: "USD"}}); err != nil {
		t.Fatal(err)
	}
	if host.HourlyPrice == nil || host.HourlyPrice.Amount != "2" || host.HourlyPrice.Currency != "USD" {
		t.Fatalf("a currency alone must change only the currency, got %+v", host.HourlyPrice)
	}
}

func TestApplySettingsRefusesACurrencyWithoutAPrice(t *testing.T) {
	host := state.Host{Ephemeral: true}
	err := applySettings(&host, contracts.Input{Args: map[string]string{paramCurrency: "EUR"}})
	if !errors.Is(err, errCurrencyWithoutPrice) {
		t.Fatalf("a currency on a host with no price must be refused, got %v", err)
	}
}

func TestFieldRefusalNamesTheFieldInItsNotice(t *testing.T) {
	err := applySettings(&state.Host{}, contracts.Input{Args: map[string]string{paramMaxSessions: "many"}})
	var refusal interface{ Notice() contracts.Notice }
	if !errors.As(err, &refusal) {
		t.Fatalf("a refused field must carry a notice, got %v", err)
	}
	notice := refusal.Notice()
	if notice.Code != contracts.CodeInvalidValue || len(notice.Args) == 0 || notice.Args[0].Value() != paramMaxSessions {
		t.Fatalf("the notice must name the refused field, got %+v", notice)
	}
}

func TestAddOutcomeListsEachStepInOrder(t *testing.T) {
	outcome := newAddOutcome(state.Host{Name: "build1", SSH: "me@build1"})
	outcome.Pass(addStepValidate)
	outcome.Pass(addStepReach)
	outcome.Pass(addStepKey)
	body, err := outcome.json()
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Registered bool `json:"registered"`
		Steps      []struct {
			Step  string `json:"step"`
			State string `json:"state"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatal(err)
	}
	want := []string{"validate", "reach", "key", "known-hosts", "provision", "register"}
	wantState := []string{"done", "done", "done", "skipped", "skipped", "skipped"}
	if decoded.Registered || len(decoded.Steps) != len(want) {
		t.Fatalf("the outcome must carry its registration and all steps, got %+v", decoded)
	}
	for idx := range want {
		if decoded.Steps[idx].Step != want[idx] || decoded.Steps[idx].State != wantState[idx] {
			t.Fatalf("step %d must be %s state=%s, got %+v", idx, want[idx], wantState[idx], decoded.Steps[idx])
		}
	}
}

func TestApplySettingsEmptyStartAtClearsIt(t *testing.T) {
	startAt := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	host := state.Host{Ephemeral: true, StartAt: &startAt}
	if err := applySettings(&host, contracts.Input{Args: map[string]string{paramStartAt: ""}}); err != nil {
		t.Fatal(err)
	}
	if host.StartAt != nil {
		t.Fatalf("an empty start time must clear it, got %v", host.StartAt)
	}
}

func TestParseStartAtKeepsAPastTimeAndStoresItInUTC(t *testing.T) {
	got, err := parseStartAt("2001-01-01T10:00:00+02:00")
	if err != nil {
		t.Fatalf("a past start time must be accepted, got %v", err)
	}
	if got.Location() != time.UTC || !got.Equal(time.Date(2001, 1, 1, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("the start time must be the same instant in UTC, got %v", got)
	}
}
