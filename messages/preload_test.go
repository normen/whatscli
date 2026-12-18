package messages

import (
	"fmt"
	"testing"
)

func TestPlanPreloadUsesTenMostRecentChatsAndMissingCount(t *testing.T) {
	db := &MessageDatabase{}
	db.Init()
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("%d@s.whatsapp.net", i)
		db.AddChat(Chat{Id: id, LastMessage: int64(100 + i)})
		if i == 10 {
			continue
		}
		total := 1
		if i == 11 {
			total = 5
		}
		for j := 0; j < total; j++ {
			db.AddMessage(Message{Id: fmt.Sprintf("%d-%d", i, j), ChatId: id, Timestamp: uint64(100 + i)}, false)
		}
	}
	db.AddChat(Chat{Id: "status@broadcast", LastMessage: 999})
	attempted := map[string]string{"9@s.whatsapp.net": "9-0"}
	items, waiting, err := planPreload(db, 5, attempted)
	if err != nil {
		t.Fatal(err)
	}
	if waiting != 1 || len(items) != 7 {
		t.Fatalf("got %d requests and %d without anchors, want 7 and 1", len(items), waiting)
	}
	for _, item := range items {
		if item.count != 4 {
			t.Fatalf("request for %s has count %d, want 4", item.chat.Id, item.count)
		}
		if item.chat.LastMessage < 102 || item.chat.LastMessage > 108 {
			t.Fatalf("unexpected chat: %#v", item.chat)
		}
	}
}
