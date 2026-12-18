package storage

import "github.com/normen/whatscli/model"

type CacheMode int

const (
	CacheCancel CacheMode = iota
	CacheUnencrypted
	CacheEncrypted
	CacheEncryptedPassphrase
	CacheMemoryOnly
)

type CacheRecovery int

const (
	CacheRecoveryCancel CacheRecovery = iota
	CacheRecoveryRetry
	CacheRecoveryKeep
	CacheRecoveryDelete
)

type MessageKind = model.MessageKind
type Message = model.Message
type Reply = model.Reply
type Chat = model.Chat
type Contact = model.Contact

const (
	MessageKindText     = model.MessageKindText
	MessageKindImage    = model.MessageKindImage
	MessageKindVideo    = model.MessageKindVideo
	MessageKindAudio    = model.MessageKindAudio
	MessageKindDocument = model.MessageKindDocument
	MessageKindSticker  = model.MessageKindSticker
	MessageKindUnknown  = model.MessageKindUnknown
	GROUPSUFFIX         = model.GROUPSUFFIX
	CONTACTSUFFIX       = model.CONTACTSUFFIX
	STATUSSUFFIX        = model.STATUSSUFFIX
)
