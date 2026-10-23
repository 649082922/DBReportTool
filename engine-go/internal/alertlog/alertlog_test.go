package alertlog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestORAStatCollectsISOEventsAndTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alert_test.log.html")
	body := `<pre>
2026-09-20T10:50:25.214706+08:00
Errors in file /u01/trace/test_arc1.trc:
ORA-1653: unable to extend table APP.T1
2026-09-20T10:51:00.000000+08:00
DB(1):WARNING: inbound connection timed out (ORA-3136)
</pre>`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	st, err := ORAStat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Count != 2 || st.Codes["ORA-01653"] != 1 || st.Codes["ORA-03136"] != 1 {
		t.Fatalf("unexpected stats: %#v", st)
	}
	if st.First != "2026-09-20 10:50:25" || st.Last != "2026-09-20 10:51:00" {
		t.Fatalf("unexpected range: %q - %q", st.First, st.Last)
	}
	if len(st.Events) != 2 {
		t.Fatalf("unexpected event count: %d", len(st.Events))
	}
	if st.Events[0].Message != "unable to extend table APP.T1" {
		t.Fatalf("unexpected message: %q", st.Events[0].Message)
	}
	if st.Events[0].Trace != "/u01/trace/test_arc1.trc" {
		t.Fatalf("unexpected trace: %q", st.Events[0].Trace)
	}
	if st.Events[1].Message != "DB(1):WARNING: inbound connection timed out (ORA-3136)" {
		t.Fatalf("unexpected embedded-code message: %q", st.Events[1].Message)
	}
}
