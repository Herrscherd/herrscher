package eventwire

import (
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

func TestCompactionDoneWireFormatIsFrozen(t *testing.T) {
	withArg := contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Reason", "bridge closed")}}
	cases := []struct {
		name string
		done CompactionDone
		want string
	}{
		{
			name: "no relayed notice",
			done: CompactionDone{Trigger: contracts.TriggerManual},
			want: `{"trigger":"manual"}`,
		},
		{
			name: "relayed notice with an argument",
			done: CompactionDone{Trigger: contracts.TriggerAutomatic, Notice: &withArg},
			want: fmt.Sprintf(`{"trigger":"automatic","notice":{"code":%d,"args":[{"name":"Reason","kind":%d,"value":"bridge closed"}]}}`, uint16(contracts.CodeCompactUnavailable), uint8(contracts.ArgText)),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := protocol.EncodeCompactionDone(tc.done)
			if err != nil {
				t.Fatalf("Encode() = %v", err)
			}
			if got != tc.want {
				t.Fatalf("Encode() = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDecodeCompactionDoneRefusesAnOlderHostsBareTrigger(t *testing.T) {
	for _, value := range []string{"automatic", "", "  manual \n"} {
		_, err := DecodeCompactionDone(value)
		if !errors.Is(err, ErrNotPayload) {
			t.Fatalf("DecodeCompactionDone(%q) = %v, want ErrNotPayload", value, err)
		}
	}
}
