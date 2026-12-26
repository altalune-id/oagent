package extract_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

var diagField = regexp.MustCompile(`(VmData|Threads):\s+(\d+)`)

func diagRun(t *testing.T, data []byte, limit int64) (bool, int, int, string) {
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$", "pdf")
	cmd.Env = []string{childMode + "=serve-pdf", "GORACE=atexit_sleep_ms=0", "GOMEMLIMIT=" + strconv.FormatInt(limit, 10)}
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return true, 0, 0, err.Error()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	peak, threads := 0, 0
	end := time.After(2 * time.Second)
	for {
		select {
		case err := <-done:
			return true, peak, threads, fmt.Sprintf("%v %.500s", err, stderr.String())
		case <-end:
			_ = cmd.Process.Kill()
			<-done
			return false, peak, threads, ""
		case <-time.After(5 * time.Millisecond):
			raw, _ := os.ReadFile("/proc/" + strconv.Itoa(cmd.Process.Pid) + "/status")
			for _, m := range diagField.FindAllStringSubmatch(string(raw), -1) {
				n, _ := strconv.Atoi(m[2])
				if m[1] == "VmData" {
					peak = max(peak, n/1024)
				} else {
					threads = max(threads, n)
				}
			}
		}
	}
}

func TestDiagLoopingChild(t *testing.T) {
	data := fixture(t, "looping_xref.pdf")
	stop := make(chan struct{})
	defer close(stop)
	for range 3 * runtime.NumCPU() {
		go func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	for _, limit := range []int64{200 << 20, 256 << 20, 1 << 30} {
		var mu sync.Mutex
		died, peakMin, peakMax, threadMax, shown := 0, 1<<30, 0, 0, 0
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				for range 10 {
					dead, peak, threads, why := diagRun(t, data, limit)
					mu.Lock()
					peakMin, peakMax, threadMax = min(peakMin, peak), max(peakMax, peak), max(threadMax, threads)
					if dead {
						died++
						if shown < 2 {
							shown++
							t.Logf("limit %d MB died: peak %d MB threads %d: %s", limit>>20, peak, threads, why)
						}
					}
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		t.Logf("SUMMARY cap %d MB: %d of 60 died early, peak VmData %d to %d MB, up to %d threads", (limit>>20)+256, died, peakMin, peakMax, threadMax)
	}
}
