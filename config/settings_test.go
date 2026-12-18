package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResetRestoresDefaultsAndPersistsThem(t *testing.T) {
	oldPath, oldConfig := configFilePath, Current()
	t.Cleanup(func() {
		configFilePath = oldPath
		current.Store(oldConfig)
	})
	configFilePath = filepath.Join(t.TempDir(), "whatscli.config")
	if err := os.WriteFile(configFilePath, []byte("[keymap]\nmessage_revoke = r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	custom := defaults()
	custom.Keymap.MessageRevoke = "r"
	custom.General.CmdPrefix = "!"
	current.Store(&custom)

	if err := Reset(); err != nil {
		t.Fatal(err)
	}
	if Current().Keymap.MessageRevoke != "Delete" || Current().General.CmdPrefix != "/" {
		t.Fatal("defaults were not applied")
	}
	if custom.Keymap.MessageRevoke != "r" || custom.General.CmdPrefix != "!" {
		t.Fatal("previous configuration snapshot was modified")
	}
	data, err := os.ReadFile(configFilePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "message_revoke") || !strings.Contains(string(data), "Delete") {
		t.Fatalf("default configuration was not saved: %s", data)
	}
}

func TestResetLeavesActiveConfigurationOnWriteFailure(t *testing.T) {
	oldPath, oldConfig := configFilePath, Current()
	t.Cleanup(func() {
		configFilePath = oldPath
		current.Store(oldConfig)
	})
	configFilePath = filepath.Join(t.TempDir(), "missing", "config")
	custom := defaults()
	custom.Keymap.MessageRevoke = "x"
	current.Store(&custom)
	if err := Reset(); err == nil {
		t.Fatal("expected configuration write error")
	}
	if Current() != &custom {
		t.Fatal("failed reset changed the active configuration")
	}
}
