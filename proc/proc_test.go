package proc

import (
	"os"
	"testing"
)

func TestSelf(t *testing.T) {
	st, err := ReadStat(os.Getpid())
	if err != nil || st.PPID != os.Getppid() {
		t.Fatal(st, err)
	}
	if same, different := SameNamespaces(st.PID, os.Getpid()); len(different) != 0 || len(same) != 7 {
		t.Error(same, different)
	}
}
