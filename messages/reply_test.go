package messages

import (
	"encoding/json"
	"testing"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func TestReplyContextAndMediaTypes(t *testing.T) {
	target := Message{
		Id: "original", ChatId: "123@g.us", SenderId: "456:2@s.whatsapp.net",
		RawMessage: &waProto.Message{Conversation: proto.String("original text")},
	}
	ctx, err := buildReplyContext(target, target.ChatId)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.GetStanzaID() != target.Id || ctx.GetParticipant() != "456@s.whatsapp.net" || ctx.GetQuotedMessage().GetConversation() != "original text" {
		t.Fatalf("incorrect reply context: %v", ctx)
	}
	tests := []struct {
		name string
		raw  *waProto.Message
	}{
		{"text", &waProto.Message{Conversation: proto.String("reply")}},
		{"image", &waProto.Message{ImageMessage: &waProto.ImageMessage{}}},
		{"video", &waProto.Message{VideoMessage: &waProto.VideoMessage{}}},
		{"audio", &waProto.Message{AudioMessage: &waProto.AudioMessage{}}},
		{"document", &waProto.Message{DocumentMessage: &waProto.DocumentMessage{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := attachReply(tt.raw, ctx); err != nil {
				t.Fatal(err)
			}
			encoded, err := proto.Marshal(tt.raw)
			if err != nil {
				t.Fatal(err)
			}
			restored := &waProto.Message{}
			if err := proto.Unmarshal(encoded, restored); err != nil {
				t.Fatal(err)
			}
			got := replyFromRaw(restored)
			if got == nil || got.MessageID != target.Id || got.Preview != "original text" || got.SenderID != "456@s.whatsapp.net" {
				t.Fatalf("reply metadata lost: %#v", got)
			}
		})
	}
	if _, err := buildReplyContext(target, "different@g.us"); err == nil {
		t.Fatal("accepted target from another chat")
	}
	target.RawMessage = nil
	if _, err := buildReplyContext(target, target.ChatId); err == nil {
		t.Fatal("accepted unavailable original")
	}
}

func TestReplyPreviewAndLegacyCacheRestore(t *testing.T) {
	ctx := &waProto.ContextInfo{
		StanzaID: proto.String("original"), Participant: proto.String("456@s.whatsapp.net"),
		QuotedMessage: &waProto.Message{ImageMessage: &waProto.ImageMessage{Caption: proto.String("photo")}},
	}
	raw := &waProto.Message{ExtendedTextMessage: &waProto.ExtendedTextMessage{Text: proto.String("reply"), ContextInfo: ctx}}
	encoded, err := proto.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(struct {
		Version   int    `json:"version"`
		AccountID string `json:"account_id"`
		Chats     []Chat `json:"chats"`
		Messages  []struct {
			Message Message `json:"message"`
			Raw     []byte  `json:"raw"`
		} `json:"messages"`
	}{
		Version: 1, AccountID: "account", Chats: []Chat{{Id: "chat"}},
		Messages: []struct {
			Message Message `json:"message"`
			Raw     []byte  `json:"raw"`
		}{{Message: Message{Id: "reply", ChatId: "chat"}, Raw: encoded}},
	})
	if err != nil {
		t.Fatal(err)
	}
	db := &MessageDatabase{}
	db.Init()
	if err := db.Restore(data, "account", hydrateCachedMessage); err != nil {
		t.Fatal(err)
	}
	msg, ok := db.GetMessage("reply")
	if !ok || msg.Reply == nil || msg.Reply.MessageID != "original" || msg.Reply.Preview != "[IMAGE] photo" {
		t.Fatalf("reply was not restored from existing cache: %#v", msg.Reply)
	}
	ctx.QuotedMessage = nil
	if got := replyFromRaw(raw); got == nil || got.Preview != "[original message unavailable]" {
		t.Fatalf("missing quote not identified: %#v", got)
	}
	ctx.QuotedMessage = &waProto.Message{DocumentWithCaptionMessage: &waProto.FutureProofMessage{
		Message: &waProto.Message{DocumentMessage: &waProto.DocumentMessage{FileName: proto.String("report.pdf")}},
	}}
	if got := replyFromRaw(raw); got == nil || got.Preview != "[DOCUMENT] report.pdf" {
		t.Fatalf("wrapped quoted document not identified: %#v", got)
	}
}
