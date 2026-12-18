package messages

import (
	"errors"
	"fmt"
	"strings"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func messageContext(raw *waProto.Message) *waProto.ContextInfo {
	if raw == nil {
		return nil
	}
	switch {
	case raw.GetExtendedTextMessage() != nil:
		return raw.GetExtendedTextMessage().GetContextInfo()
	case raw.GetImageMessage() != nil:
		return raw.GetImageMessage().GetContextInfo()
	case raw.GetVideoMessage() != nil:
		return raw.GetVideoMessage().GetContextInfo()
	case raw.GetAudioMessage() != nil:
		return raw.GetAudioMessage().GetContextInfo()
	case raw.GetDocumentMessage() != nil:
		return raw.GetDocumentMessage().GetContextInfo()
	case raw.GetStickerMessage() != nil:
		return raw.GetStickerMessage().GetContextInfo()
	default:
		return nil
	}
}

func quotedPreview(raw *waProto.Message) string {
	if raw == nil {
		return "[original message unavailable]"
	}
	raw = events.UnwrapMessage(proto.Clone(raw).(*waProto.Message))
	switch {
	case raw.GetConversation() != "":
		return raw.GetConversation()
	case raw.GetExtendedTextMessage() != nil:
		if text := raw.GetExtendedTextMessage().GetText(); text != "" {
			return text
		}
		return "[original message unavailable]"
	case raw.GetImageMessage() != nil:
		return mediaDisplayText(MessageKindImage, "", raw.GetImageMessage().GetCaption())
	case raw.GetVideoMessage() != nil:
		return mediaDisplayText(MessageKindVideo, "", raw.GetVideoMessage().GetCaption())
	case raw.GetAudioMessage() != nil:
		return mediaDisplayText(MessageKindAudio, "", "")
	case raw.GetDocumentMessage() != nil:
		doc := raw.GetDocumentMessage()
		return mediaDisplayText(MessageKindDocument, doc.GetFileName(), doc.GetCaption())
	case raw.GetStickerMessage() != nil:
		return "[sticker]"
	default:
		return "[original message unavailable]"
	}
}

func replyFromRaw(raw *waProto.Message) *Reply {
	ctx := messageContext(raw)
	if ctx == nil || (ctx.GetStanzaID() == "" && ctx.GetQuotedMessage() == nil) {
		return nil
	}
	return &Reply{MessageID: ctx.GetStanzaID(), SenderID: ctx.GetParticipant(), Preview: quotedPreview(ctx.GetQuotedMessage())}
}

func hydrateCachedMessage(msg *Message) {
	if msg.Reply == nil && msg.RawMessage != nil {
		msg.Reply = replyFromRaw(msg.RawMessage)
	}
}

func buildReplyContext(target Message, chatID string) (*waProto.ContextInfo, error) {
	if target.Id == "" || target.ChatId != chatID || target.RawMessage == nil {
		return nil, errors.New("original message is unavailable or belongs to another chat")
	}
	sender, err := types.ParseJID(target.SenderId)
	if err != nil || sender.IsEmpty() {
		return nil, fmt.Errorf("cannot identify original message sender %q", target.SenderId)
	}
	return &waProto.ContextInfo{
		StanzaID:      proto.String(target.Id),
		Participant:   proto.String(sender.ToNonAD().String()),
		QuotedMessage: proto.Clone(target.RawMessage).(*waProto.Message),
	}, nil
}

func attachReply(raw *waProto.Message, ctx *waProto.ContextInfo) error {
	if ctx == nil {
		return nil
	}

	switch {
	case raw.GetConversation() != "":
		raw.ExtendedTextMessage = &waProto.ExtendedTextMessage{Text: raw.Conversation, ContextInfo: ctx}
		raw.Conversation = nil
	case raw.GetImageMessage() != nil:
		raw.ImageMessage.ContextInfo = ctx
	case raw.GetVideoMessage() != nil:
		raw.VideoMessage.ContextInfo = ctx
	case raw.GetAudioMessage() != nil:
		raw.AudioMessage.ContextInfo = ctx
	case raw.GetDocumentMessage() != nil:
		raw.DocumentMessage.ContextInfo = ctx
	default:
		return errors.New("message type cannot include a reply")
	}
	return nil
}

func mediaDisplayText(kind MessageKind, fileName, caption string) string {
	label := "[FILE]"
	switch kind {
	case MessageKindImage:
		label = "[IMAGE]"
	case MessageKindVideo:
		label = "[VIDEO]"
	case MessageKindAudio:
		label = "[AUDIO]"
	case MessageKindDocument:
		label = "[DOCUMENT]"
	}
	parts := []string{label}
	if fileName != "" && kind == MessageKindDocument {
		parts = append(parts, fileName)
	}
	if caption != "" {
		parts = append(parts, caption)
	}
	return strings.Join(parts, " ")
}
