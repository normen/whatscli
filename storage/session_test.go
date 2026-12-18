package storage

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/types"
)

func TestOpenSessionStoreUsesPureGoSQLite(t *testing.T) {
	container, err := OpenSessionStore(context.Background(), filepath.Join(t.TempDir(), "session.db"))
	if err != nil {
		t.Fatalf("failed to open session store: %v", err)
	}
	t.Cleanup(func() {
		if err := container.Close(); err != nil {
			t.Errorf("failed to close session store: %v", err)
		}
	})
	if _, err := container.GetFirstDevice(context.Background()); err != nil {
		t.Fatalf("failed to initialize session store: %v", err)
	}
}

func TestSessionStoreWaitsForConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.db")
	container, err := OpenSessionStore(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := container.Close(); err != nil {
			t.Errorf("failed to close session store: %v", err)
		}
	})
	device := container.NewDevice()
	jid := types.NewJID("123", types.DefaultUserServer)
	device.ID = &jid
	device.Account = &waAdv.ADVSignedDeviceIdentity{
		Details:             []byte("details"),
		AccountSignature:    make([]byte, 64),
		AccountSignatureKey: make([]byte, 32),
		DeviceSignature:     make([]byte, 64),
	}
	if err := device.Save(context.Background()); err != nil {
		t.Fatal(err)
	}

	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := other.Close(); err != nil {
			t.Errorf("failed to close second database: %v", err)
		}
	})
	tx, err := other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.Exec("CREATE TABLE lock_test (id INTEGER)"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	const writers = 8
	start := make(chan struct{})
	results := make(chan error, writers)
	var ready sync.WaitGroup
	ready.Add(writers)
	for i := 0; i < writers; i++ {
		go func(i int) {
			ready.Done()
			<-start
			results <- device.Sessions.PutSession(ctx, fmt.Sprintf("peer-%d", i), []byte("session"))
		}(i)
	}
	ready.Wait()
	close(start)
	time.Sleep(200 * time.Millisecond)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < writers; i++ {
		if err := <-results; err != nil {
			t.Errorf("concurrent session write failed: %v", err)
		}
	}
}
