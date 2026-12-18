package storage

import (
	"encoding/json"
	"errors"
	"fmt"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

type cachedMessage struct {
	Message Message `json:"message"`
	Raw     []byte  `json:"raw,omitempty"`
}

type cacheSnapshot struct {
	Version   int             `json:"version"`
	AccountID string          `json:"account_id,omitempty"`
	Chats     []Chat          `json:"chats"`
	Contacts  []Contact       `json:"contacts"`
	Messages  []cachedMessage `json:"messages"`
}

func (md *MessageDatabase) Snapshot(accountID string) ([]byte, error) {
	md.messageLock.RLock()
	defer md.messageLock.RUnlock()
	md.chatLock.RLock()
	defer md.chatLock.RUnlock()
	md.contactLock.RLock()
	defer md.contactLock.RUnlock()

	snapshot := cacheSnapshot{Version: 1, AccountID: accountID}
	for _, chat := range md.chats {
		snapshot.Chats = append(snapshot.Chats, chat)
	}
	for _, contact := range md.contacts {
		snapshot.Contacts = append(snapshot.Contacts, contact)
	}
	for _, msg := range md.messagesById {
		stored := cachedMessage{Message: msg}
		stored.Message.RawMessage = nil
		if msg.RawMessage != nil {
			raw, err := proto.Marshal(msg.RawMessage)
			if err != nil {
				return nil, fmt.Errorf("cannot encode message %s: %w", msg.Id, err)
			}
			stored.Raw = raw
		}
		snapshot.Messages = append(snapshot.Messages, stored)
	}
	return json.Marshal(snapshot)
}

func (md *MessageDatabase) Restore(data []byte, accountID string, hydrateMessage func(*Message)) error {
	if hydrateMessage == nil {
		return errors.New("message hydration is required to restore the cache")
	}
	var snapshot cacheSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return fmt.Errorf("invalid cache contents: %w", err)
	}
	if snapshot.Version != 1 {
		return errors.New("unsupported cache contents")
	}
	hasCachedData := len(snapshot.Chats) > 0 || len(snapshot.Contacts) > 0 || len(snapshot.Messages) > 0
	if snapshot.AccountID != accountID && (snapshot.AccountID != "" || hasCachedData) {
		return errors.New("message cache belongs to a different or unknown WhatsApp account")
	}
	if accountID == "" && hasCachedData {
		return errors.New("cannot verify the WhatsApp account for cached history")
	}
	chats := make(map[string]Chat, len(snapshot.Chats))
	contacts := make(map[string]Contact, len(snapshot.Contacts))
	messages := make(map[string][]Message)
	byID := make(map[string]Message, len(snapshot.Messages))
	for _, chat := range snapshot.Chats {
		if chat.Id == "" {
			return errors.New("cache contains a chat without an ID")
		}
		chats[chat.Id] = chat
	}
	for _, contact := range snapshot.Contacts {
		if contact.Id == "" {
			return errors.New("cache contains a contact without an ID")
		}
		contacts[contact.Id] = contact
	}
	for _, stored := range snapshot.Messages {
		msg := stored.Message
		if msg.Id == "" || msg.ChatId == "" {
			return errors.New("cache contains a message without an ID or chat")
		}
		if _, exists := byID[msg.Id]; exists {
			return errors.New("cache contains duplicate message IDs")
		}
		if len(stored.Raw) > 0 {
			msg.RawMessage = &waProto.Message{}
			if err := proto.Unmarshal(stored.Raw, msg.RawMessage); err != nil {
				return fmt.Errorf("invalid cached message %s: %w", msg.Id, err)
			}
		}
		hydrateMessage(&msg)
		messages[msg.ChatId] = append(messages[msg.ChatId], msg)
		byID[msg.Id] = msg
	}

	md.messageLock.Lock()
	defer md.messageLock.Unlock()
	md.chatLock.Lock()
	defer md.chatLock.Unlock()
	md.contactLock.Lock()
	defer md.contactLock.Unlock()
	md.messages, md.messagesById, md.chats, md.contacts = messages, byID, chats, contacts
	return nil
}
