// this package manages the messages
package messages

import (
	"io"

	"github.com/normen/whatscli/storage"
)

// TODO: move these funcs/interface to channels
type UiMessageHandler interface {
	NewMessage(Message)
	NewScreen([]Message)
	SetChats([]Chat)
	ClearHistory()
	ReplySent(chatID, replyID string, token uint64)
	PrintError(error)
	PrintText(string)
	PrintFile(string)
	SetStatus(SessionStatus)
	OpenFile(string)
	ShowQRWaiting()
	ShowQRCode(string) error
	HideQRCode()
	ChooseCacheMode(allowMemoryOnly bool) CacheMode
	ConfirmMemoryOnly() bool
	ConfirmResetAll() bool
	ResetConfig() error
	PromptCachePassphrase(confirm bool) (string, bool)
	RecoverCache(error) CacheRecovery
	GetWriter() io.Writer
}

type CacheMode = storage.CacheMode

const (
	CacheCancel              = storage.CacheCancel
	CacheUnencrypted         = storage.CacheUnencrypted
	CacheEncrypted           = storage.CacheEncrypted
	CacheEncryptedPassphrase = storage.CacheEncryptedPassphrase
	CacheMemoryOnly          = storage.CacheMemoryOnly
)

type CacheRecovery = storage.CacheRecovery

const (
	CacheRecoveryCancel = storage.CacheRecoveryCancel
	CacheRecoveryRetry  = storage.CacheRecoveryRetry
	CacheRecoveryKeep   = storage.CacheRecoveryKeep
	CacheRecoveryDelete = storage.CacheRecoveryDelete
)

// data struct for current session status
type SessionStatus struct {
	BatteryCharge    int
	BatteryLoading   bool
	BatteryPowersave bool
	Connected        bool
	LastSeen         string
}

// message struct for battery messages
type BatteryMsg struct {
	charge    int
	loading   bool
	powersave bool
}

// message struct for status messages
type StatusMsg struct {
	connected bool
	err       error
}

// message object for commands
type Command struct {
	Name       string
	Params     []string
	ChatID     string
	ReplyID    string
	ReplyToken uint64
}

type MessageKind = storage.MessageKind

const (
	MessageKindText     = storage.MessageKindText
	MessageKindImage    = storage.MessageKindImage
	MessageKindVideo    = storage.MessageKindVideo
	MessageKindAudio    = storage.MessageKindAudio
	MessageKindDocument = storage.MessageKindDocument
	MessageKindSticker  = storage.MessageKindSticker
	MessageKindUnknown  = storage.MessageKindUnknown
)

// internal message representation to abstract from message lib
type Message = storage.Message
type Reply = storage.Reply

// internal contact representation to abstract from message lib
type Chat = storage.Chat
type Contact = storage.Contact
type MessageDatabase = storage.MessageDatabase

const GROUPSUFFIX = storage.GROUPSUFFIX
const CONTACTSUFFIX = storage.CONTACTSUFFIX
const STATUSSUFFIX = storage.STATUSSUFFIX
