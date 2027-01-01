// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

//go:build linux && !race

package measure

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

// The guides say that a computer with 2 GB is enough, and docs/measurements.md that the server takes about 100 MB
// of it. Here more happens at the same moment.
const mayTake = 150 // MB

// TestTheServerFitsASmallComputer runs the real program on one processor, as the smallest computers of the guides
// have. While ten phones send, one person looks through the table, and another one saves everything as a file.
// If one of them took all records into memory at once, this many would show it. The race detector needs many
// times the memory and the time, so this file is not part of tests that use it.
func TestTheServerFitsASmallComputer(t *testing.T) {
	const records, phones, each = 30_000, 10, 50
	folder := t.TempDir()
	config := site.Config{Data: filepath.Join(folder, "data"), KeyFile: filepath.Join(folder, "keys.json")}
	f := fill(t, config, records, phones)
	program := filepath.Join(folder, "obhijatra")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, "../../cmd/obhijatra").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	s := start(t, program, config)
	s.ask(t, "POST", "/api/v1/login", map[string]any{"email": "selina.parvin@example.org", "password": testkit.Password})
	before := s.memory(t, "VmRSS")

	form, sent := "/api/v1/forms/"+f.Form, make(chan struct{})
	// again does something until the phones are done, but at least once, and says how often.
	again := func(do func()) chan int {
		done := make(chan int)
		go func() {
			for n := 1; ; n++ {
				do()
				select {
				case <-sent:
					done <- n
					return
				default:
				}
			}
		}()
		return done
	}
	tables := again(func() {
		var page struct {
			Rows []any `json:"rows"`
		}
		poor := map[string]any{"all": []any{map[string]any{"field": "district", "op": "eq", "value": "sylhet"}}}
		for _, which := range []map[string]any{{}, {"where": poor}, {"search": "Visit 4711"}} {
			b := s.ask(t, "POST", form+"/submissions/query", map[string]any{"records": which, "fields": []string{"district", "name"}, "sort": "money/income", "limit": 100, "count": true})
			if err := json.Unmarshal(b, &page); err != nil || len(which) == 0 && len(page.Rows) != 100 {
				t.Errorf("the table has %d records: %v", len(page.Rows), err)
			}
		}
	})
	files := again(func() {
		var file struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(s.ask(t, "POST", form+"/exports", map[string]any{"format": "csv", "records": map[string]any{}, "headers": "names", "values": "names", "system": true}), &file); err != nil {
			t.Error(err)
		}
		if lines := firstTable(t, s.ask(t, "GET", form+"/exports/"+file.ID, nil)); lines <= records {
			t.Errorf("the file has %d lines for %d records", lines, records)
		}
	})
	stats := send(t, s.url, f, each)
	close(sent)
	t.Logf("%d records arrived in %v, while the table was asked for %d times and the file %d times", stats.Records, stats.Total.Round(time.Second), <-tables, <-files)
	if stats.Records != phones*each {
		t.Errorf("%d records were sent, want %d", stats.Records, phones*each)
	}
	most := s.memory(t, "VmHWM")
	t.Logf("the program took %d MB after the start, and %d MB at most", before, most)
	if most > mayTake {
		t.Errorf("the program took %d MB, and may take %d", most, mayTake)
	}
}

// firstTable counts the lines of the table with the records; a second one in the same ZIP file has the
// members of each household.
func firstTable(t *testing.T, file []byte) int {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Error(err)
		return 0
	}
	table, err := z.File[0].Open()
	if err != nil {
		t.Error(err)
		return 0
	}
	defer table.Close()
	b, err := io.ReadAll(table)
	if err != nil {
		t.Error(err)
	}
	return bytes.Count(b, []byte("\n"))
}

type running struct {
	url     string
	pid     int
	browser *http.Client
}

func start(t *testing.T, program string, config site.Config) running {
	t.Helper()
	//nolint:gosec // the program that was built a moment ago
	c := exec.CommandContext(t.Context(), program, "serve", "-listen", "127.0.0.1:0", "-data", config.Data, "-keys", config.KeyFile)
	c.Env = append(os.Environ(), "GOMAXPROCS=1")
	c.Cancel = func() error { return c.Process.Signal(os.Interrupt) }
	c.WaitDelay = 30 * time.Second
	log, err := c.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Signal(os.Interrupt)
		_ = c.Wait()
	})
	ready := make(chan string, 1)
	go func() {
		for lines := bufio.NewScanner(log); lines.Scan(); {
			if m := regexp.MustCompile(`ready address=(\S+)`).FindStringSubmatch(lines.Text()); m != nil {
				ready <- m[1]
			}
		}
	}()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	s := running{pid: c.Process.Pid, browser: &http.Client{Jar: jar, Timeout: 2 * time.Minute}}
	select {
	case s.url = <-ready:
	case <-time.After(time.Minute):
		t.Fatal("the program did not get ready")
	}
	return s
}

// ask is also used beside the test itself, so it does not end it.
func (s running) ask(t *testing.T, method, path string, in any) []byte {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Error(err)
	}
	r, err := http.NewRequestWithContext(t.Context(), method, s.url+path, bytes.NewReader(b))
	if err != nil {
		t.Error(err)
		return nil
	}
	r.Header.Set("X-Obhijatra", "1")
	r.Header.Set("Content-Type", "application/json")
	res, err := s.browser.Do(r)
	if err != nil {
		t.Error(err)
		return nil
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Errorf("%s %s: %s %.300s %v", method, path, res.Status, out, err)
	}
	return out
}

// memory reads a figure that the system has about the program, in MB.
func (s running) memory(t *testing.T, name string) int {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", s.pid))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(name + `:\s+(\d+) kB`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("the system does not say %s", name)
	}
	kb, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatal(err)
	}
	return kb / 1000
}
