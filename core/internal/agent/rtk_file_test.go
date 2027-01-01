package agent

import "testing"

func TestAnAgentCondensesItsOutputOnlyWhenItsFileSaysOn(t *testing.T) {
	home := t.TempDir()
	if readAgent("eve", home).RTK {
		t.Fatal("an agent without the file condenses its output")
	}
	for value, want := range map[string]bool{"on": true, "ON": true, "off": false, "": false} {
		writeSwitchFileForTest(t, home, rtkFile, value)
		if got := readAgent("eve", home).RTK; got != want {
			t.Errorf("with %q in the file, RTK = %v, want %v", value, got, want)
		}
	}
}
