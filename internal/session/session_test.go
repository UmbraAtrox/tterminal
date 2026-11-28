package session

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/uatx/tterminal/internal/config"
	"github.com/uatx/tterminal/internal/types"
)

func TestSessionWaitAndScreen(t *testing.T) {
	cfg := config.Default()
	manager := NewManager(cfg)
	defer manager.Shutdown()

	created, err := manager.Open(context.Background(), OpenRequest{
		Backend: types.BackendPTY,
		PTY:     PTYOpen{Argv: []string{"/bin/sh", "-c", "printf hello; sleep 0.1; printf world"}},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	result, err := created.Wait(ctx, WaitRequest{Until: "regex", Pattern: "world", TimeoutMS: 2000, MaxBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reason != "regex" {
		t.Fatalf("reason = %q, want regex", result.Reason)
	}
	data := created.Ring().Read(0, 4096).Data
	if !strings.Contains(string(data), "hello") || !strings.Contains(string(data), "world") {
		t.Fatalf("data = %q", data)
	}
	snapshot := created.Screen().Snapshot()
	if !strings.Contains(snapshot.Text, "hello") {
		t.Fatalf("screen = %q", snapshot.Text)
	}
}

func TestSessionExec(t *testing.T) {
	cfg := config.Default()
	manager := NewManager(cfg)
	defer manager.Shutdown()

	created, err := manager.Open(context.Background(), OpenRequest{
		Backend: types.BackendPTY,
		PTY:     PTYOpen{Argv: []string{"/bin/sh", "-i"}},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	result, err := created.Exec(context.Background(), ExecRequest{Command: "printf EXEC_OK"}, 3000)
	if err != nil {
		t.Fatal(err)
	}
	if result.TimedOut || result.Exit.Code != 0 {
		t.Fatalf("exec result = %+v", result)
	}
	data := created.Ring().Read(result.RangeStart, 4096).Data
	if !strings.Contains(string(data), "EXEC_OK") {
		t.Fatalf("data = %q", string(data))
	}
}

func TestSessionExecCommandsAndScript(t *testing.T) {
	cfg := config.Default()
	manager := NewManager(cfg)
	defer manager.Shutdown()

	created, err := manager.Open(context.Background(), OpenRequest{
		Backend: types.BackendPTY,
		PTY:     PTYOpen{Argv: []string{"/bin/sh", "-i"}},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	result, err := created.Exec(context.Background(), ExecRequest{Commands: []string{"printf CMD1_OK\n", "printf CMD2_OK\n"}}, 3000)
	if err != nil {
		t.Fatal(err)
	}
	data := created.Ring().Read(result.RangeStart, 4096).Data
	if !strings.Contains(string(data), "CMD1_OK") || !strings.Contains(string(data), "CMD2_OK") {
		t.Fatalf("commands data = %q", string(data))
	}

	result, err = created.Exec(context.Background(), ExecRequest{Script: "printf 'SCRIPT_OK\n'\nprintf 'SCRIPT_DONE\n'"}, 3000)
	if err != nil {
		t.Fatal(err)
	}
	data = created.Ring().Read(result.RangeStart, 4096).Data
	if !strings.Contains(string(data), "SCRIPT_OK") || !strings.Contains(string(data), "SCRIPT_DONE") {
		t.Fatalf("script data = %q", string(data))
	}

	entries := created.History(10, 0, 0)
	if len(entries) != 2 {
		t.Fatalf("history entries = %d", len(entries))
	}
	if !strings.Contains(entries[0].Command, "SCRIPT_OK") || !strings.Contains(entries[1].Command, "CMD1_OK") {
		t.Fatalf("history = %+v", entries)
	}
}

func TestManagerNamedReuse(t *testing.T) {
	cfg := config.Default()
	manager := NewManager(cfg)
	defer manager.Shutdown()

	open := func(name string, reuse bool, ownerUID int) (*Session, error) {
		return manager.Open(context.Background(), OpenRequest{
			Backend:  types.BackendPTY,
			PTY:      PTYOpen{Argv: []string{"/bin/sh", "-c", "sleep 5"}},
			Cols:     80,
			Rows:     24,
			Name:     name,
			Reuse:    reuse,
			OwnerUID: ownerUID,
		})
	}

	first, err := open("build", false, 1000)
	if err != nil {
		t.Fatal(err)
	}
	second, err := open("build", true, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID() != second.ID() || second.Name() != "build" {
		t.Fatalf("reuse = %s, %q, want %s", second.ID(), second.Name(), first.ID())
	}
	if _, err := open("build", false, 1000); err == nil {
		t.Fatal("expected duplicate name error")
	}
	other, err := open("build", false, 1001)
	if err != nil {
		t.Fatal(err)
	}
	if other.ID() == first.ID() {
		t.Fatal("name should be scoped by owner UID")
	}
}
