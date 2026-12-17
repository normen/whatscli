package messages

import (
	"encoding/json"
	"testing"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestOnDemandHistoryPreservesUnreadState(t *testing.T) {
	ui := &cacheTestUI{}
	sm := &SessionManager{db: &MessageDatabase{}, uiHandler: ui}
	sm.db.Init()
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

func TestCacheSnapshotRestoresMessagesAndUnread(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "chat", Name: "Chat", LastMessage: 10})
	db.AddMessage(Message{Id: "m", ChatId: "chat", Timestamp: 10, Text: "hello", RawMessage: &waProto.Message{Conversation: proto.String("hello")}}, false)
	db.UpdateChatUnread("chat", 3)
	data, err := db.snapshot("account-a")
	if err != nil {
		t.Fatal(err)
	}
	restored := &MessageDatabase{}
	restored.Init()
	if err := restored.restore(data, "account-a"); err != nil {
		t.Fatal(err)
	}
	msg, ok := restored.GetMessage("m")
	if !ok || !msg.Unread || msg.RawMessage.GetConversation() != "hello" {
		t.Fatalf("message not restored: %#v", msg)
	}
	if chats := restored.GetChatIds(); len(chats) != 1 || chats[0].Unread != 3 {
		t.Fatalf("unread count not preserved: %#v", chats)
	}
}

func TestCacheSnapshotRejectsDifferentAccount(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "chat", Name: "Chat"})
	db.AddMessage(Message{Id: "m", ChatId: "chat", Text: "private"}, false)
	data, err := db.snapshot("account-a")
	if err != nil {
		t.Fatal(err)
	}

	restored := &MessageDatabase{}
	restored.Init()
	if err := restored.restore(data, "account-b"); err == nil {
		t.Fatal("cache for another account was accepted")
	}
	if chats := restored.GetChatIds(); len(chats) != 0 {
		t.Fatalf("mismatched cache changed database state: %#v", chats)
	}
	if err := restored.restore(data, "account-a"); err != nil {
		t.Fatalf("matching account could not restore cache: %v", err)
	}
}

func TestLegacyCacheWithHistoryRequiresAccountIdentity(t *testing.T) {
	data, err := json.Marshal(cacheSnapshot{
		Version: 1,
		Chats:   []Chat{{Id: "chat", Name: "Chat"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	db := &MessageDatabase{}
	db.Init()
	if err := db.restore(data, "account-a"); err == nil {
		t.Fatal("legacy cache without account identity was accepted")
	}
	if chats := db.GetChatIds(); len(chats) != 0 {
		t.Fatalf("legacy cache changed database state: %#v", chats)
	}
}

func TestUnreadHistoryUsesLatestTimestamps(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()
	db.AddChat(Chat{Id: "chat"})
	db.AddMessage(Message{Id: "new", ChatId: "chat", Timestamp: 20}, false)
	db.AddMessage(Message{Id: "old", ChatId: "chat", Timestamp: 10}, false)
	db.UpdateChatUnread("chat", 1)
	msg, _ := db.GetMessage("new")
	old, _ := db.GetMessage("old")
	if !msg.Unread || old.Unread {
		t.Fatal("unread flag did not follow message timestamps")
	}
}

func TestAddMessageAndMarkChatRead(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()

	first := Message{
		Id:           "msg-1",
		ChatId:       "123@s.whatsapp.net",
		ContactId:    "123@s.whatsapp.net",
		ContactName:  "Alice",
		ContactShort: "Alice",
		Timestamp:    100,
		Text:         "hello",
		Kind:         MessageKindText,
	}
	second := Message{
		Id:           "msg-2",
		ChatId:       "123@s.whatsapp.net",
		ContactId:    "123@s.whatsapp.net",
		ContactName:  "Alice",
		ContactShort: "Alice",
		Timestamp:    101,
		Text:         "[IMAGE]",
		Kind:         MessageKindImage,
	}

	if !db.AddMessage(first, false) {
		t.Fatal("expected first message to be new")
	}
	if !db.AddMessage(second, true) {
		t.Fatal("expected second message to be new")
	}

	msgs := db.GetMessages(first.ChatId)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Id != "msg-1" || msgs[1].Id != "msg-2" {
		t.Fatalf("messages not sorted by timestamp: %#v", msgs)
	}

	chats := db.GetChatIds()
	if len(chats) != 1 {
		t.Fatalf("expected 1 chat, got %d", len(chats))
	}
	if chats[0].Unread != 1 {
		t.Fatalf("expected unread count 1, got %d", chats[0].Unread)
	}

	cleared := db.MarkChatRead(first.ChatId)
	if len(cleared) != 1 || cleared[0].Id != "msg-2" {
		t.Fatalf("expected msg-2 to be cleared, got %#v", cleared)
	}

	chats = db.GetChatIds()
	if chats[0].Unread != 0 {
		t.Fatalf("expected unread count 0 after mark read, got %d", chats[0].Unread)
	}
}

func TestUpdateChatUnreadMarksLatestIncomingMessages(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()

	for idx := 0; idx < 4; idx++ {
		db.AddMessage(Message{
			Id:           string(rune('a' + idx)),
			ChatId:       "group@g.us",
			SenderId:     "user@s.whatsapp.net",
			ContactId:    "user@s.whatsapp.net",
			ContactName:  "User",
			ContactShort: "User",
			Timestamp:    uint64(idx + 1),
			FromMe:       idx == 0,
			Text:         "payload",
			Kind:         MessageKindText,
		}, false)
	}

	db.UpdateChatUnread("group@g.us", 2)

	msgs := db.GetMessages("group@g.us")
	unread := 0
	for _, msg := range msgs {
		if msg.Unread {
			unread++
		}
	}
	if unread != 2 {
		t.Fatalf("expected 2 unread messages, got %d", unread)
	}
}
