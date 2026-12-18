package messages

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/normen/whatscli/config"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

type preloadRequest struct {
	client     *whatsmeow.Client
	generation uint64
}

type preloadItem struct {
	chat   Chat
	oldest Message
	count  int
}

func planPreload(db *MessageDatabase, count int, attempted map[string]string) ([]preloadItem, int, error) {
	chats, err := recentChats(db.GetChatIds(), 10)
	items := make([]preloadItem, 0, len(chats))
	waiting := 0
	for _, chat := range chats {
		existing := db.GetMessages(chat.Id)
		if len(existing) >= count {
			continue
		}
		oldest, ok := db.GetOldestMessage(chat.Id)
		if !ok {
			waiting++
			continue
		}
		if attempted[chat.Id] == oldest.Id {
			continue
		}
		items = append(items, preloadItem{chat: chat, oldest: oldest, count: count - len(existing)})
	}
	return items, waiting, err
}

func (sm *SessionManager) schedulePreload(client *whatsmeow.Client, generation uint64) {
	if client == nil || sm.preloadChannel == nil {
		return
	}
	sm.preloadMu.Lock()
	defer sm.preloadMu.Unlock()
	request := preloadRequest{client: client, generation: generation}
	select {
	case sm.preloadChannel <- request:
	default:
		select {
		case <-sm.preloadChannel:
		default:
		}
		sm.preloadChannel <- request
	}
}

func (sm *SessionManager) runPreload() {
	var lastGeneration uint64
	attempted := make(map[string]string)
	for job := range sm.preloadChannel {
		client := job.client
		if job.generation != lastGeneration {
			attempted = make(map[string]string)
			lastGeneration = job.generation
		}
		if !client.IsConnected() {
			continue
		}
		count := config.Current().General.BacklogMsgQuantity
		if count <= 0 {
			sm.uiHandler.PrintError(errors.New("backlog_msg_quantity must be greater than zero to preload history"))
			continue
		}
		requested := 0
		items, waiting, err := planPreload(sm.db, count, attempted)
		if err != nil {
			sm.uiHandler.PrintError(err)
		}
		for _, item := range items {
			if !client.IsConnected() {
				break
			}
			sm.eventMu.Lock()
			if job.generation != sm.eventGeneration {
				sm.eventMu.Unlock()
				break
			}
			sm.eventMu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			err := requestOlderHistory(ctx, client, item.chat.Id, item.oldest, item.count)
			cancel()
			if err != nil {
				sm.uiHandler.PrintError(fmt.Errorf("cannot preload history for %s: %w", item.chat.Name, err))
				continue
			}
			attempted[item.chat.Id] = item.oldest.Id
			requested++
		}
		if requested > 0 {
			sm.uiHandler.PrintText(fmt.Sprintf("Requested history for %d recent chats; waiting for WhatsApp to sync.", requested))
		}
		if waiting > 0 {
			sm.uiHandler.PrintText(fmt.Sprintf("Waiting for WhatsApp to sync an initial message for %d recent chats.", waiting))
		}
	}
}

func recentChats(chats []Chat, limit int) ([]Chat, error) {
	recent := make([]Chat, 0, limit)
	var invalid error
	for _, chat := range chats {
		if chat.LastMessage <= 0 {
			continue
		}
		jid, err := types.ParseJID(chat.Id)
		if err != nil {
			invalid = errors.Join(invalid, fmt.Errorf("invalid chat ID %q: %w", chat.Id, err))
			continue
		}
		switch jid.Server {
		case types.DefaultUserServer, types.LegacyUserServer, types.HiddenUserServer,
			types.HostedServer, types.HostedLIDServer, types.GroupServer:
		default:
			continue
		}
		if len(recent) == limit {
			break
		}
		recent = append(recent, chat)
	}
	return recent, invalid
}

func requestOlderHistory(ctx context.Context, client *whatsmeow.Client, chatID string, oldest Message, count int) error {
	jid, err := types.ParseJID(chatID)
	if err != nil {
		return fmt.Errorf("invalid chat ID: %w", err)
	}
	sender := types.EmptyJID
	if oldest.SenderId != "" {
		sender, err = types.ParseJID(oldest.SenderId)
		if err != nil {
			return fmt.Errorf("invalid message sender: %w", err)
		}
	}
	request := client.BuildHistorySyncRequest(&types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat: jid, Sender: sender, IsFromMe: oldest.FromMe,
			IsGroup: strings.Contains(chatID, GROUPSUFFIX),
		},
		ID: types.MessageID(oldest.Id), Timestamp: time.Unix(int64(oldest.Timestamp), 0),
	}, count)
	if _, err := client.SendPeerMessage(ctx, request); err != nil {
		return fmt.Errorf("failed to request history: %w", err)
	}
	return nil
}
