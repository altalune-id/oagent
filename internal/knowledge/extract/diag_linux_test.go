package extract_test

import (
	"bytes"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func TestDiagLoopingChild(t *testing.T) {
	data := fixture(t, "looping_xref.pdf")
	for _, limit := range []int64{256 << 20, 1 << 50} {
		died := 0
		for i := range 25 {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$", "pdf")
			cmd.Env = []string{childMode + "=serve-pdf", "GORACE=atexit_sleep_ms=0", "GOMEMLIMIT=" + strconv.FormatInt(limit, 10)}
			cmd.Stdin = bytes.NewReader(data)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(50 * time.Millisecond)
			status, _ := os.ReadFile("/proc/" + strconv.Itoa(cmd.Process.Pid) + "/status")
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				died++
				t.Logf("limit %d run %d died: %v\n%.600s", limit, i, err, stderr.String())
			case <-time.After(2 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
			if i == 0 {
				t.Logf("limit %d: %q", limit, regexp.MustCompile(`Vm(Data|RSS|Size):.*`).FindAllString(string(status), -1))
			}
		}
		t.Logf("SUMMARY limit %d: %d of 25 died early", limit, died)
	}
}
