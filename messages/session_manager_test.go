package messages

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/normen/whatscli/cache"
	"github.com/normen/whatscli/config"
	"github.com/normen/whatscli/storage"
	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type recentChatTestUI struct {
	UiMessageHandler
	texts  []string
	errors []error
}

func (*recentChatTestUI) SetChats([]Chat)         {}
func (u *recentChatTestUI) PrintText(text string) { u.texts = append(u.texts, text) }
func (u *recentChatTestUI) PrintError(err error)  { u.errors = append(u.errors, err) }

type recentChatTestSource struct {
	isReady bool
	calls   int
	load    func() ([]*types.GroupInfo, error)
}

func (s *recentChatTestSource) ready() bool { return s.isReady }
func (*recentChatTestSource) contacts(context.Context) (map[types.JID]types.ContactInfo, error) {
	return nil, nil
}
func (s *recentChatTestSource) groups(context.Context) ([]*types.GroupInfo, error) {
	s.calls++
	return s.load()
}

func TestRecentChatsWaitForAuthenticationAndRetryAfterDisconnect(t *testing.T) {
	ui := &recentChatTestUI{}
	sm := &SessionManager{db: &MessageDatabase{}, uiHandler: ui, eventGeneration: 1, chatLoadGeneration: 1}
	sm.db.Init()
	sm.cacheManager = storage.NewManager(sm.db, ui, filepath.Join(t.TempDir(), "cache"), hydrateCachedMessage)
	source := &recentChatTestSource{load: func() ([]*types.GroupInfo, error) {
		return nil, whatsmeow.ErrIQDisconnected
	}}
	sm.loadRecentChats(source, nil, 1, 1)
	if source.calls != 0 {
		t.Fatal("groups queried before authentication")
	}
	source.isReady = true
	sm.loadRecentChats(source, nil, 1, 1)
	if len(ui.errors) != 0 || len(ui.texts) == 0 || !strings.Contains(ui.texts[0], "reload after reconnecting") {
		t.Fatalf("disconnect not reported as retryable: texts=%v errors=%v", ui.texts, ui.errors)
	}
	sm.chatLoadGeneration++
	source.load = func() ([]*types.GroupInfo, error) {
		return []*types.GroupInfo{{JID: types.NewJID("123", types.GroupServer), GroupName: types.GroupName{Name: "Group"}}}, nil
	}
	sm.loadRecentChats(source, nil, 1, 2)
	if chats := sm.db.GetChatIds(); len(chats) != 1 || chats[0].Name != "Group" {
		t.Fatalf("groups were not loaded after reconnection: %#v", chats)
	}
}

func TestStaleGroupLoadDoesNotOverwriteNewConnection(t *testing.T) {
	ui := &recentChatTestUI{}
	sm := &SessionManager{db: &MessageDatabase{}, uiHandler: ui, eventGeneration: 1, chatLoadGeneration: 1}
	sm.db.Init()
	sm.cacheManager = storage.NewManager(sm.db, ui, filepath.Join(t.TempDir(), "cache"), hydrateCachedMessage)
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	source := &recentChatTestSource{isReady: true, load: func() ([]*types.GroupInfo, error) {
		close(started)
		<-release
		return nil, errors.New("old connection failed")
	}}
	go func() {
		defer close(done)
		sm.loadRecentChats(source, nil, 1, 1)
	}()
	<-started
	sm.eventMu.Lock()
	sm.chatLoadGeneration++
	sm.eventMu.Unlock()
	close(release)
	<-done
	if len(ui.errors) != 0 || len(ui.texts) != 0 || len(sm.db.GetChatIds()) != 0 {
		t.Fatalf("stale connection changed state: texts=%v errors=%v", ui.texts, ui.errors)
	}
}

func TestRecentChatsReportsGroupErrors(t *testing.T) {
	ui := &recentChatTestUI{}
	sm := &SessionManager{db: &MessageDatabase{}, uiHandler: ui}
	sm.db.Init()
	sm.cacheManager = storage.NewManager(sm.db, ui, filepath.Join(t.TempDir(), "cache"), hydrateCachedMessage)
	source := &recentChatTestSource{isReady: true, load: func() ([]*types.GroupInfo, error) {
		return nil, errors.New("access denied")
	}}
	sm.loadRecentChats(source, nil, 0, 0)
	if len(ui.errors) != 1 || !strings.Contains(ui.errors[0].Error(), "access denied") {
		t.Fatalf("group error not reported: %v", ui.errors)
	}
}

type historyTestUI struct{ UiMessageHandler }

func (historyTestUI) SetChats([]Chat)  {}
func (historyTestUI) PrintText(string) {}
func (historyTestUI) PrintError(error) {}

func TestOnDemandHistoryPreservesUnreadState(t *testing.T) {
	ui := historyTestUI{}
	sm := &SessionManager{db: &MessageDatabase{}, uiHandler: ui}
	sm.db.Init()
	sm.cacheManager = storage.NewManager(sm.db, ui, filepath.Join(t.TempDir(), "cache"), hydrateCachedMessage)
	sm.db.AddChat(Chat{Id: "123@s.whatsapp.net", Name: "Chat"})
	sm.db.AddMessage(Message{Id: "m", ChatId: "123@s.whatsapp.net", Timestamp: 1}, true)
	event := &events.HistorySync{Data: &waProto.HistorySync{
		SyncType: waProto.HistorySync_ON_DEMAND.Enum(),
		Conversations: []*waProto.Conversation{{
			ID: proto.String("123@s.whatsapp.net"), Name: proto.String("Chat"), UnreadCount: proto.Uint32(0),
		}},
	}}
	(&eventHandler{sm: sm}).Handle(event)
	msg, _ := sm.db.GetMessage("m")
	if !msg.Unread || sm.db.GetChatIds()[0].Unread != 1 {
		t.Fatal("on-demand history changed unread state")
	}
}

func TestDownloadFileNameSanitizesPathTraversal(t *testing.T) {
	msg := Message{
		Id:       "msg-1",
		FileName: "../../.ssh/authorized_keys",
	}

	got := downloadFileName(msg)
	if got != "authorized_keys" {
		t.Fatalf("expected sanitized basename, got %q", got)
	}
}

func TestDownloadFileNameSanitizesWindowsPathTraversal(t *testing.T) {
	msg := Message{
		Id:       "msg-2",
		FileName: `..\..\AppData\Roaming\startup.bat`,
	}

	got := downloadFileName(msg)
	if got != "startup.bat" {
		t.Fatalf("expected sanitized basename, got %q", got)
	}
}

func TestDownloadFileNameFallsBackForInvalidName(t *testing.T) {
	msg := Message{
		Id:       "msg-3",
		FileName: "..",
		MimeType: "image/png",
	}

	got := downloadFileName(msg)
	if got != "msg-3.png" {
		t.Fatalf("expected fallback filename, got %q", got)
	}
}

type resetTestUI struct {
	UiMessageHandler
	confirmed bool
	texts     []string
	errors    []error
}

func (u *resetTestUI) ConfirmResetAll() bool        { return u.confirmed }
func (*resetTestUI) ResetConfig() error             { return config.Reset() }
func (*resetTestUI) ClearHistory()                  {}
func (*resetTestUI) ChooseCacheMode(bool) CacheMode { return CacheUnencrypted }
func (u *resetTestUI) PrintText(text string)        { u.texts = append(u.texts, text) }
func (u *resetTestUI) PrintError(err error)         { u.errors = append(u.errors, err) }

func TestResetAllRequiresConfirmationAndResetsLocalState(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_CONFIG_HOME", dir)
	xdg.Reload()
	config.InitConfig()
	configPath := config.GetConfigFilePath()
	dbPath := config.GetSessionFilePath() + ".db"
	if filepath.Dir(configPath) != filepath.Join(dir, "whatscli") || filepath.Dir(dbPath) != filepath.Join(dir, "whatscli") {
		t.Fatal("test paths are not isolated")
	}
	if err := os.WriteFile(configPath, []byte("[keymap]\nmessage_revoke = r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	config.InitConfig()
	ui := &resetTestUI{}
	sm := &SessionManager{}
	sm.Init(ui)
	if err := sm.cacheManager.EnableMemoryOnly(); err != nil {
		t.Fatal(err)
	}
	cachePath := config.GetSessionFilePath() + ".messages"
	if _, err := cache.Create(cachePath, false, "", cache.SystemKeys(), []byte("current")); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Create(cachePath+".backup-123", false, "", cache.SystemKeys(), []byte("old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte("session"), 0600); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(dir, "download")
	if err := os.WriteFile(unrelated, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}

	sm.execCommand(Command{Name: "reset", Params: []string{"-a"}})
	if _, err := os.Stat(dbPath); err != nil || config.Current().Keymap.MessageRevoke != "r" {
		t.Fatal("cancelled reset modified state")
	}
	sm.execCommand(Command{Name: "reset", Params: []string{"-unknown"}})
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatal("invalid option modified state")
	}
	sm.execCommand(Command{Name: "reset"})
	if _, err := os.Stat(cachePath + ".disabled"); err != nil || config.Current().Keymap.MessageRevoke != "r" {
		t.Fatal("plain reset changed configuration or cache preference")
	}
	if err := os.WriteFile(dbPath, []byte("session"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Create(cachePath, false, "", cache.SystemKeys(), []byte("current")); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Create(cachePath+".backup-123", false, "", cache.SystemKeys(), []byte("old")); err != nil {
		t.Fatal(err)
	}
	ui.confirmed = true
	sm.execCommand(Command{Name: "reset", Params: []string{"-a"}})
	if len(ui.errors) != 0 {
		t.Fatalf("reset failed: %v", ui.errors)
	}
	for _, path := range []string{dbPath, cachePath, cachePath + ".backup-123", cachePath + ".disabled"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("reset did not remove %s: %v", path, err)
		}
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("reset removed unrelated file: %v", err)
	}
	if config.Current().Keymap.MessageRevoke != "Delete" {
		t.Fatal("reset did not apply default keymap")
	}
	config.InitConfig()
	if config.Current().Keymap.MessageRevoke != "Delete" {
		t.Fatal("default keymap was not preserved on reload")
	}
	if err := sm.cacheManager.Open(""); err != nil {
		t.Fatalf("cache setup failed after reset: %v", err)
	}
	if _, err := os.Stat(cachePath); err != nil {
		t.Fatalf("cache preference was not reset: %v", err)
	}
}
