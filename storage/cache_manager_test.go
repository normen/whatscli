package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/normen/whatscli/cache"
)

type cacheTestUI struct {
	CacheUI
	errors []error
	mode   CacheMode
}

func (u *cacheTestUI) ChooseCacheMode(_ bool) CacheMode {
	if u.mode == CacheCancel {
		return CacheUnencrypted
	}
	return u.mode
}
func (*cacheTestUI) PrintText(string)       {}
func (u *cacheTestUI) PrintError(err error) { u.errors = append(u.errors, err) }
func (*cacheTestUI) SetChats([]Chat)        {}

func TestCacheRecoveryKeepsOrDeletesOnlyItsOwnBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.messages")
	if _, err := cache.Create(path, false, "", cache.SystemKeys(), []byte("old")); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(dir, "other.messages.backup-123")
	if err := os.WriteFile(unrelated, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	ui := &cacheTestUI{}
	sm := &Manager{db: &MessageDatabase{}, uiHandler: ui, path: path, hydrateMessage: noHydration}
	sm.db.Init()
	if _, err := sm.replaceCache(path, false, "", CacheUnencrypted, ""); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		found = found || strings.HasPrefix(entry.Name(), backupPrefix(path))
	}
	if !found {
		t.Fatal("old cache was not preserved")
	}
	if _, err := sm.replaceCache(path, true, "", CacheUnencrypted, ""); err != nil {
		t.Fatal(err)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), backupPrefix(path)) {
			t.Fatalf("old cache was not deleted: %s", entry.Name())
		}
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}
	if len(ui.errors) != 0 {
		t.Fatalf("unexpected recovery errors: %v", ui.errors)
	}
}

func TestMemoryOnlyDeletesCacheAndPersistsPreference(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.messages")
	ui := &cacheTestUI{mode: CacheUnencrypted}
	sm := &Manager{db: &MessageDatabase{}, uiHandler: ui, path: path, hydrateMessage: noHydration}
	sm.db.Init()
	if err := sm.openCacheAt(path, "account"); err != nil {
		t.Fatal(err)
	}
	sm.db.AddMessage(Message{Id: "one", ChatId: "chat", Text: "private"}, false)
	sm.Save()
	backup := path + ".backup-123"
	if _, err := cache.Create(backup, false, "", cache.SystemKeys(), []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := sm.enableMemoryOnly(path); err != nil {
		t.Fatal(err)
	}
	sm.Save()
	for _, name := range []string{path, backup} {
		if _, err := os.Stat(name); !os.IsNotExist(err) {
			t.Fatalf("cache still exists or could not be checked: %s: %v", name, err)
		}
	}
	if _, ok := sm.db.GetMessage("one"); !ok {
		t.Fatal("switching modes discarded in-memory history")
	}
	restarted := &Manager{db: &MessageDatabase{}, uiHandler: ui, path: path, hydrateMessage: noHydration}
	restarted.db.Init()
	if err := restarted.openCacheAt(path, "account"); err != nil {
		t.Fatal(err)
	}
	if !restarted.memoryOnly || restarted.cache != nil {
		t.Fatal("memory-only preference was not restored")
	}
	restarted.db.AddMessage(Message{Id: "two", ChatId: "chat", Text: "new"}, false)
	restarted.Save()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("message cache was created in memory-only mode: %v", err)
	}
	if err := restarted.enablePersistentCache(path, CacheUnencrypted, ""); err != nil {
		t.Fatal(err)
	}
	restored := &Manager{db: &MessageDatabase{}, uiHandler: ui, path: path, hydrateMessage: noHydration}
	restored.db.Init()
	if err := restored.openCacheAt(path, "account"); err != nil {
		t.Fatal(err)
	}
	if msg, ok := restored.db.GetMessage("two"); !ok || msg.Text != "new" {
		t.Fatal("in-memory history was not saved when caching was re-enabled")
	}
}

func TestInitialMemoryOnlyDoesNotCreateCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.messages")
	sm := &Manager{db: &MessageDatabase{}, uiHandler: &cacheTestUI{mode: CacheMemoryOnly}, path: path, hydrateMessage: noHydration}
	sm.db.Init()
	if err := sm.openCacheAt(path, "account"); err != nil {
		t.Fatal(err)
	}
	sm.db.AddMessage(Message{Id: "one", ChatId: "chat", Text: "private"}, false)
	sm.Save()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("message cache was created: %v", err)
	}
	if _, err := os.Stat(path + ".disabled"); err != nil {
		t.Fatalf("memory-only preference was not saved: %v", err)
	}
}

func TestMemoryOnlyDeletionFailureIsReportedAndSavingDisabled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.messages")
	ui := &cacheTestUI{}
	sm := &Manager{db: &MessageDatabase{}, uiHandler: ui, path: path, hydrateMessage: noHydration}
	sm.db.Init()
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "blocker"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sm.enableMemoryOnly(path); err == nil {
		t.Fatal("deletion failure was not reported")
	}
	if !sm.memoryOnly || sm.cache != nil {
		t.Fatal("saving was not disabled after deletion failure")
	}
	if err := sm.openCacheAt(path, ""); err == nil {
		t.Fatal("reconnect did not retry the failed deletion")
	}
}
