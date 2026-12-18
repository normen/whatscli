package main

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"codeberg.org/tslocum/cbind"
	"github.com/gdamore/tcell/v2"
	"github.com/normen/whatscli/config"
	"github.com/normen/whatscli/input"
	"github.com/normen/whatscli/messages"
	"github.com/normen/whatscli/qrcode"
	"github.com/normen/whatscli/ui"
	"github.com/rivo/tview"
	"github.com/skratchdot/open-golang/open"
	"github.com/zyedidia/clipboard"
)

var VERSION string = "v1.1.6"

var sndTxt string = ""
var currentReceiver messages.Chat = messages.Chat{}
var curRegions []messages.Message

var textView *tview.TextView
var treeView *tview.TreeView
var textInput *tview.InputField
var topBar *tview.TextView
var infoBar *tview.TextView
var replyBar *tview.TextView
var inputPanel *tview.Flex
var gridLayout *tview.Grid

type replyDraft struct {
	message messages.Message
	token   uint64
}

var replyDrafts = make(map[string]replyDraft)
var nextReplyToken uint64

var chatRoot *tview.TreeNode
var app *tview.Application
var messagePages *tview.Pages

var sessionManager *messages.SessionManager

var keyBindings *cbind.Configuration

var uiHandler messages.UiMessageHandler
var historyGeneration atomic.Uint64

func main() {
	config.InitConfig()
	uiHandler = UiHandler{}
	sessionManager = &messages.SessionManager{}
	sessionManager.Init(uiHandler)

	app = tview.NewApplication()

	sideBarWidth := config.Current().Ui.ChatSidebarWidth
	gridLayout = tview.NewGrid()
	gridLayout.SetRows(1, 0, 1)
	gridLayout.SetColumns(sideBarWidth, 0, sideBarWidth)
	gridLayout.SetBorders(true)
	gridLayout.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])
	gridLayout.SetBordersColor(tcell.ColorNames[config.Current().Colors.Borders])

	cmdPrefix := config.Current().General.CmdPrefix
	topBar = tview.NewTextView()
	topBar.SetDynamicColors(true)
	topBar.SetScrollable(false)
	topBar.SetText("[::b] WhatsCLI " + VERSION + "  [-::d]" + config.Current().Keymap.EmojiPicker + " emojis | " + cmdPrefix + "help or " + config.Current().Keymap.CommandHelp + " for help")
	topBar.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])

	infoBar = tview.NewTextView()
	infoBar.SetDynamicColors(true)
	UpdateStatusBar(messages.SessionStatus{})

	textView = tview.NewTextView().
		SetDynamicColors(true).
		SetRegions(true).
		SetWordWrap(true).
		SetChangedFunc(func() {
			app.Draw()
		})
	textView.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])
	textView.SetTextColor(tcell.ColorNames[config.Current().Colors.Text])

	PrintHelp()

	textInput = tview.NewInputField()
	textInput.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])
	textInput.SetFieldBackgroundColor(tcell.ColorNames[config.Current().Colors.InputBackground])
	textInput.SetFieldTextColor(tcell.ColorNames[config.Current().Colors.InputText])
	textInput.SetChangedFunc(func(change string) {
		sndTxt = change
	})
	textInput.SetDoneFunc(EnterCommand)
	textInput.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			if _, ok := replyDrafts[currentReceiver.Id]; ok {
				delete(replyDrafts, currentReceiver.Id)
				updateReplyBar()
				return nil
			}
		}
		if event.Key() == tcell.KeyDown {
			offset, _ := textView.GetScrollOffset()
			offset += 1
			textView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyUp {
			offset, _ := textView.GetScrollOffset()
			offset -= 1
			textView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyPgDn {
			offset, _ := textView.GetScrollOffset()
			offset += 10
			textView.ScrollTo(offset, 0)
			return nil
		}
		if event.Key() == tcell.KeyPgUp {
			offset, _ := textView.GetScrollOffset()
			offset -= 10
			textView.ScrollTo(offset, 0)
			return nil
		}
		return event
	})

	gridLayout.AddItem(topBar, 0, 0, 1, 4, 0, 0, false)
	gridLayout.AddItem(infoBar, 2, 0, 1, 1, 0, 0, false)
	gridLayout.AddItem(MakeTree(), 1, 0, 1, 1, 0, 0, false)
	messagePages = tview.NewPages().AddPage("messages", textView, true, true)
	gridLayout.AddItem(messagePages, 1, 1, 1, 3, 0, 0, false)
	replyBar = tview.NewTextView().SetDynamicColors(true)
	replyBar.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])
	inputPanel = tview.NewFlex().SetDirection(tview.FlexRow).AddItem(textInput, 1, 0, true)
	gridLayout.AddItem(inputPanel, 2, 1, 1, 3, 0, 0, false)

	app.SetRoot(gridLayout, true)
	app.SetAfterDrawFunc(func(screen tcell.Screen) {
		ui.HighlightFocusedPane(screen, treeView, messagePages, textInput)
	})
	app.EnableMouse(true)
	app.SetFocus(textInput)
	if err := sessionManager.StartManager(); err != nil {
		PrintError(err)
	}
	LoadShortcuts()
	app.Run()
}

// creates the TreeView for chats
func MakeTree() *tview.TreeView {
	rootDir := "Chats"
	chatRoot = tview.NewTreeNode(rootDir).
		SetColor(tcell.ColorNames[config.Current().Colors.ListHeader])
	treeView = tview.NewTreeView().
		SetRoot(chatRoot).
		SetCurrentNode(chatRoot)
	treeView.SetBackgroundColor(tcell.ColorNames[config.Current().Colors.Background])

	// If a chat was selected, open it.
	treeView.SetChangedFunc(func(node *tview.TreeNode) {
		reference := node.GetReference()
		if reference == nil {
			SetDisplayedChat(messages.Chat{"", false, "", 0, 0})
			return // Selecting the root node does nothing.
		}
		children := node.GetChildren()
		if len(children) == 0 {
			// Load and show files in this directory.
			recv := reference.(messages.Chat)
			SetDisplayedChat(recv)
		} else {
			// Collapse if visible, expand if collapsed.
			node.SetExpanded(!node.IsExpanded())
		}
	})
	return treeView
}

func handleFocusMessage(ev *tcell.EventKey) *tcell.EventKey {
	if !textView.HasFocus() {
		app.SetFocus(textView)
		if curRegions != nil && len(curRegions) > 0 {
			textView.Highlight(curRegions[len(curRegions)-1].Id)
		}
	}
	return nil
}

func handleFocusInput(ev *tcell.EventKey) *tcell.EventKey {
	ResetMsgSelection()
	if !textInput.HasFocus() {
		app.SetFocus(textInput)
	}
	return nil
}

func handleFocusContacts(ev *tcell.EventKey) *tcell.EventKey {
	ResetMsgSelection()
	if !treeView.HasFocus() {
		app.SetFocus(treeView)
	}
	return nil
}

func handleSwitchPanels(ev *tcell.EventKey) *tcell.EventKey {
	switch {
	case textInput.HasFocus():
		return handleFocusContacts(ev)
	case treeView.HasFocus():
		return handleFocusMessage(ev)
	default:
		return handleFocusInput(ev)
	}
}

func handleCommand(command string) func(ev *tcell.EventKey) *tcell.EventKey {
	return func(ev *tcell.EventKey) *tcell.EventKey {
		sessionManager.CommandChannel <- messages.Command{Name: command}
		return nil
	}
}

func handleCopyUser(ev *tcell.EventKey) *tcell.EventKey {
	if hls := textView.GetHighlights(); len(hls) > 0 {
		for _, val := range curRegions {
			if val.Id == hls[0] {
				clipboard.WriteAll(val.ContactId, "clipboard")
				PrintText("copied id of " + val.ContactName + " to clipboard")
			}
		}
		ResetMsgSelection()
	} else if currentReceiver.Id != "" {
		clipboard.WriteAll(currentReceiver.Id, "clipboard")
		PrintText("copied id of " + currentReceiver.Name + " to clipboard")
	}
	return nil
}

func handlePasteUser(ev *tcell.EventKey) *tcell.EventKey {
	if clip, err := safeReadClipboard(); err == nil {
		textInput.SetText(textInput.GetText() + " " + clip)
	} else {
		PrintError(err)
	}
	return nil
}

func safeReadClipboard() (clip string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("clipboard paste is unavailable: %v", rec)
		}
	}()
	return clipboard.ReadAll("clipboard")
}

func handleQuit(ev *tcell.EventKey) *tcell.EventKey {
	sessionManager.CommandChannel <- messages.Command{Name: "disconnect"}
	app.Stop()
	return nil
}

func handleHelp(ev *tcell.EventKey) *tcell.EventKey {
	PrintHelp()
	return nil
}

func handleMessageCommand(command string) func(ev *tcell.EventKey) *tcell.EventKey {
	return func(ev *tcell.EventKey) *tcell.EventKey {
		hls := textView.GetHighlights()
		if len(hls) > 0 {
			sessionManager.CommandChannel <- messages.Command{Name: command, Params: []string{hls[0]}}
			ResetMsgSelection()
			app.SetFocus(textInput)
		}
		return nil
	}
}

func handleReply(_ *tcell.EventKey) *tcell.EventKey {
	highlights := textView.GetHighlights()
	if len(highlights) == 0 || currentReceiver.Id == "" {
		return nil
	}
	for _, msg := range curRegions {
		if msg.Id == highlights[0] {
			if msg.RawMessage == nil {
				PrintError(fmt.Errorf("cannot reply: original message is unavailable"))
				return nil
			}
			nextReplyToken++
			replyDrafts[currentReceiver.Id] = replyDraft{message: msg, token: nextReplyToken}
			updateReplyBar()
			ResetMsgSelection()
			app.SetFocus(textInput)
			return nil
		}
	}
	return nil
}

func handleJumpToReply(_ *tcell.EventKey) *tcell.EventKey {
	highlights := textView.GetHighlights()
	if len(highlights) == 0 {
		return nil
	}
	for _, msg := range curRegions {
		if msg.Id == highlights[0] && msg.Reply != nil {
			for _, target := range curRegions {
				if target.Id == msg.Reply.MessageID {
					textView.Highlight(target.Id)
					textView.ScrollToHighlight()
					return nil
				}
			}
			PrintError(fmt.Errorf("original message is not in the loaded history"))
			break
		}
	}
	return nil
}

func previewText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 90 {
		return string(runes[:89]) + "…"
	}
	return text
}

func updateReplyBar() {
	if inputPanel == nil {
		return
	}
	inputPanel.Clear()
	if draft, ok := replyDrafts[currentReceiver.Id]; ok {
		msg := draft.message
		name := msg.ContactShort
		if msg.FromMe {
			name = "Me"
		}
		replyBar.SetText("[aqua]↪ Replying to " + tview.Escape(name) + ": " + tview.Escape(previewText(msg.Text)) + " (Esc to cancel)[-]")
		inputPanel.AddItem(replyBar, 1, 0, false)
		gridLayout.SetRows(1, 0, 2)
	} else {
		gridLayout.SetRows(1, 0, 1)
	}
	inputPanel.AddItem(textInput, 1, 0, true)
}

func handleMessagesMove(amount int) func(ev *tcell.EventKey) *tcell.EventKey {
	return func(ev *tcell.EventKey) *tcell.EventKey {
		if curRegions == nil || len(curRegions) == 0 {
			return nil
		}
		hls := textView.GetHighlights()
		if len(hls) > 0 {
			newId := GetOffsetMsgId(hls[0], amount)
			if newId != "" {
				textView.Highlight(newId)
			}
		} else {
			if amount < 0 {
				textView.Highlight(curRegions[0].Id)
			} else {
				textView.Highlight(curRegions[len(curRegions)-1].Id)
			}
		}
		textView.ScrollToHighlight()
		return nil
	}
}

func handleChatPanelUp(ev *tcell.EventKey) *tcell.EventKey {
	//TODO: scroll selection in treeView? or chatRoot? How?
	return ev
}

func handleChatPanelDown(ev *tcell.EventKey) *tcell.EventKey {
	return ev
}

func handleMessagesLast(ev *tcell.EventKey) *tcell.EventKey {
	if curRegions == nil || len(curRegions) == 0 {
		return nil
	}
	textView.Highlight(curRegions[len(curRegions)-1].Id)
	textView.ScrollToHighlight()
	return nil
}

func handleMessagesFirst(ev *tcell.EventKey) *tcell.EventKey {
	if curRegions == nil || len(curRegions) == 0 {
		return nil
	}
	textView.Highlight(curRegions[0].Id)
	textView.ScrollToHighlight()
	return nil
}

func handleExitMessages(ev *tcell.EventKey) *tcell.EventKey {
	if curRegions == nil || len(curRegions) == 0 {
		return nil
	}
	ResetMsgSelection()
	app.SetFocus(textInput)
	return nil
}

func handleEmojiPicker(_ *tcell.EventKey) *tcell.EventKey {
	if page, _ := messagePages.GetFrontPage(); page != "messages" {
		return nil
	}
	closePicker := func() {
		messagePages.SwitchToPage("messages")
		messagePages.RemovePage("emoji")
		app.SetFocus(textInput)
	}
	layout, search := input.NewEmojiPicker(
		func(p tview.Primitive) { app.SetFocus(p) },
		func(value string) {
			input.InsertText(textInput, value)
			closePicker()
		},
		closePicker,
	)
	messagePages.AddAndSwitchToPage("emoji", layout, true)
	app.SetFocus(search)
	return nil
}

// load the key map
func LoadShortcuts() {
	// global bindings for app
	keyBindings = cbind.NewConfiguration()
	if err := keyBindings.Set(config.Current().Keymap.FocusMessages, handleFocusMessage); err != nil {
		PrintErrorMsg("focus_messages:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.FocusInput, handleFocusInput); err != nil {
		PrintErrorMsg("focus_input:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.FocusChats, handleFocusContacts); err != nil {
		PrintErrorMsg("focus_contacts:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.EmojiPicker, handleEmojiPicker); err != nil {
		PrintErrorMsg("emoji_picker:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.SwitchPanels, handleSwitchPanels); err != nil {
		PrintErrorMsg("switch_panels:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.CommandRead, handleCommand("read")); err != nil {
		PrintErrorMsg("command_read:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.Copyuser, handleCopyUser); err != nil {
		PrintErrorMsg("copyuser:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.Pasteuser, handlePasteUser); err != nil {
		PrintErrorMsg("pasteuser:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.CommandBacklog, handleCommand("backlog")); err != nil {
		PrintErrorMsg("command_backlog:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.CommandConnect, handleCommand("login")); err != nil {
		PrintErrorMsg("command_connect:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.CommandQuit, handleQuit); err != nil {
		PrintErrorMsg("command_quit:", err)
	}
	if err := keyBindings.Set(config.Current().Keymap.CommandHelp, handleHelp); err != nil {
		PrintErrorMsg("command_help:", err)
	}
	decoder := &input.UnicodeKeyDecoder{}
	app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		event, invalid := decoder.Decode(event)
		if invalid {
			PrintError(fmt.Errorf("could not read an incomplete Unicode character"))
		}
		if event == nil {
			return nil
		}
		if page, _ := messagePages.GetFrontPage(); page == "emoji" || page == "cache" {
			return event
		}
		return keyBindings.Capture(event)
	})
	// bindings for chat message text view
	keysMessages := cbind.NewConfiguration()
	if err := keysMessages.Set(config.Current().Keymap.MessageDownload, handleMessageCommand("download")); err != nil {
		PrintErrorMsg("message_download:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.MessageOpen, handleMessageCommand("open")); err != nil {
		PrintErrorMsg("message_open:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.Copyuser, handleCopyUser); err != nil {
		PrintErrorMsg("copyuser:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.Pasteuser, handlePasteUser); err != nil {
		PrintErrorMsg("pasteuser:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.MessageShow, handleMessageCommand("show")); err != nil {
		PrintErrorMsg("message_show:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.MessageUrl, handleMessageCommand("url")); err != nil {
		PrintErrorMsg("message_url:", err)
	}
	if err := keysMessages.Set(config.Current().Keymap.MessageInfo, handleMessageCommand("info")); err != nil {
		PrintErrorMsg("message_info:", err)
	}
	replyKey := config.Current().Keymap.MessageReply
	jumpKey := config.Current().Keymap.MessageJump
	revokeKey := config.Current().Keymap.MessageRevoke
	if err := keysMessages.Set(replyKey, handleReply); err != nil {
		PrintErrorMsg("message_reply:", err)
	}
	if shortcutsConflict(jumpKey, replyKey) {
		PrintError(fmt.Errorf("message_jump conflicts with message_reply; choose a different key"))
	} else if err := keysMessages.Set(jumpKey, handleJumpToReply); err != nil {
		PrintErrorMsg("message_jump:", err)
	}
	if shortcutsConflict(revokeKey, replyKey) || shortcutsConflict(revokeKey, jumpKey) {
		PrintError(fmt.Errorf("message_revoke conflicts with a reply shortcut; choose a different key (for example Delete)"))
	} else if err := keysMessages.Set(revokeKey, handleMessageCommand("revoke")); err != nil {
		PrintErrorMsg("message_revoke:", err)
	}
	keysMessages.SetKey(tcell.ModNone, tcell.KeyEscape, handleExitMessages)
	keysMessages.SetKey(tcell.ModNone, tcell.KeyUp, handleMessagesMove(-1))
	keysMessages.SetKey(tcell.ModNone, tcell.KeyDown, handleMessagesMove(1))
	keysMessages.SetKey(tcell.ModNone, tcell.KeyPgUp, handleMessagesMove(-10))
	keysMessages.SetKey(tcell.ModNone, tcell.KeyPgDn, handleMessagesMove(10))
	keysMessages.SetRune(tcell.ModNone, 'k', handleMessagesMove(-1))
	keysMessages.SetRune(tcell.ModNone, 'j', handleMessagesMove(1))
	keysMessages.SetRune(tcell.ModNone, 'g', handleMessagesFirst)
	keysMessages.SetRune(tcell.ModNone, 'G', handleMessagesLast)
	keysMessages.SetRune(tcell.ModCtrl, 'u', handleMessagesMove(-10))
	keysMessages.SetRune(tcell.ModCtrl, 'd', handleMessagesMove(10))
	textView.SetInputCapture(keysMessages.Capture)
	keysChatPanel := cbind.NewConfiguration()
	keysChatPanel.SetRune(tcell.ModCtrl, 'u', handleChatPanelUp)
	keysChatPanel.SetRune(tcell.ModCtrl, 'd', handleChatPanelDown)
	treeView.SetInputCapture(keysChatPanel.Capture)
}

func shortcutsConflict(first, second string) bool {
	mod1, key1, rune1, err1 := cbind.Decode(first)
	mod2, key2, rune2, err2 := cbind.Decode(second)
	if err1 != nil || err2 != nil {
		return false
	}
	if key1 == tcell.KeyTab && mod1&tcell.ModShift != 0 {
		mod1 ^= tcell.ModShift
		key1 = tcell.KeyBacktab
	}
	if key2 == tcell.KeyTab && mod2&tcell.ModShift != 0 {
		mod2 ^= tcell.ModShift
		key2 = tcell.KeyBacktab
	}
	if mod1 != mod2 || key1 != key2 {
		return false
	}
	return key1 != tcell.KeyRune || rune1 == rune2
}

// prints help to chat view
func PrintHelp() {
	cmdPrefix := config.Current().General.CmdPrefix
	fmt.Fprintln(textView, "[-::u]Keys:[-::-]")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "Global")
	fmt.Fprintln(textView, "[::b] Up/Down[::-] = Scroll history/chats")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.SwitchPanels, "[::-] = Switch input/chats/messages")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.FocusMessages, "[::-] = Focus message panel")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.FocusChats, "[::-] = Focus chats")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.EmojiPicker, "[::-] = Search and insert emoji")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.CommandQuit, "[::-] = Exit app")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "[-::-]Message panel[-::-]")
	fmt.Fprintln(textView, "[::b] Up/Down[::-] = select message")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageDownload, "[::-] = Download attachment")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageOpen, "[::-] = Download & open attachment")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageShow, "[::-] = Download & show image using", config.Current().General.ShowCommand)
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageUrl, "[::-] = Find URL in message and open it")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageReply, "[::-] = Reply")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageJump, "[::-] = Jump to quoted message")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageRevoke, "[::-] = Revoke message")
	fmt.Fprintln(textView, "[::b]", config.Current().Keymap.MessageInfo, "[::-] = Info about message")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "Config file in ->", config.GetConfigFilePath())
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "Type [::b]"+cmdPrefix+"commands[::-] to see all commands")
	fmt.Fprintln(textView, "")
}

func PrintCommands() {
	cmdPrefix := config.Current().General.CmdPrefix
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "[-::u]Commands:[-::-]")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "[-::-]Global[-::-]")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"connect [::-]or[::b]", config.Current().Keymap.CommandConnect, "[::-] = (Re)Connect to server")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"disconnect[::-]  = Close the connection")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"logout[::-]  = Remove login data from computer")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"reset[::-]  = Remove stored session and reconnect cleanly")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"reset -a[::-] = Reset session, cache, preferences and configuration")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"cacheoff[::-] = Keep history in memory only; delete stored caches")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"cacheon[::-] = Store message history on disk")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"quit [::-]or[::b]", config.Current().Keymap.CommandQuit, "[::-] = Exit app")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "[-::-]Chat[-::-]")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"backlog [::-]or[::b]", config.Current().Keymap.CommandBacklog, "[::-] = load next", config.Current().General.BacklogMsgQuantity, "previous messages")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"read [::-]or[::b]", config.Current().Keymap.CommandRead, "[::-] = mark new messages in chat as read")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"upload[::-] /path/to/file  = Upload any file as document")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"sendimage[::-] /path/to/file  = Send image message")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"sendvideo[::-] /path/to/file  = Send video message")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"sendaudio[::-] /path/to/file  = Send audio message")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "[-::-]Groups[-::-]")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"leave[::-]  = Leave group")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"create[::-] [user-id[] [user-id[] Group Subject  = Create group with users")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"subject[::-] New Subject  = Change subject of group")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"add[::-] [user-id[]  = Add user to group")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"remove[::-] [user-id[]  = Remove user from group")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"admin[::-] [user-id[]  = Set admin role for user in group")
	fmt.Fprintln(textView, "[::b] "+cmdPrefix+"removeadmin[::-] [user-id[]  = Remove admin role for user in group")
	fmt.Fprintln(textView, "")
	fmt.Fprintln(textView, "Use[::b]", config.Current().Keymap.Copyuser, "[::-]to copy a selected user id to clipboard")
	fmt.Fprintln(textView, "Use[::b]", config.Current().Keymap.Pasteuser, "[::-]to paste clipboard to text input")
	fmt.Fprintln(textView, "")
}

// called when text is entered by the user
func EnterCommand(key tcell.Key) {
	if sndTxt == "" {
		return
	}
	if key == tcell.KeyEsc {
		textInput.SetText("")
		return
	}
	cmdPrefix := config.Current().General.CmdPrefix
	if sndTxt == cmdPrefix+"help" {
		PrintHelp()
		textInput.SetText("")
		return
	}
	if sndTxt == cmdPrefix+"commands" {
		PrintCommands()
		textInput.SetText("")
		return
	}
	if sndTxt == cmdPrefix+"quit" {
		sessionManager.CommandChannel <- messages.Command{Name: "disconnect"}
		app.Stop()
		return
	}
	if strings.HasPrefix(sndTxt, cmdPrefix) {
		cmd := strings.TrimPrefix(sndTxt, cmdPrefix)
		var params []string
		if strings.Index(cmd, " ") >= 0 {
			cmdParts := strings.Split(cmd, " ")
			cmd = cmdParts[0]
			params = cmdParts[1:]
		}
		command := messages.Command{Name: cmd, Params: params}
		switch cmd {
		case "upload", "sendimage", "sendvideo", "sendaudio":
			command.ChatID = currentReceiver.Id
			command.ReplyID = replyDrafts[currentReceiver.Id].message.Id
			command.ReplyToken = replyDrafts[currentReceiver.Id].token
		}
		sessionManager.CommandChannel <- command
		textInput.SetText("")
		return
	}
	if currentReceiver.Id == "" {
		PrintText("no receiver")
		textInput.SetText("")
		return
	}
	// no command, send as message
	msg := messages.Command{
		Name:       "send",
		Params:     []string{currentReceiver.Id, sndTxt},
		ReplyID:    replyDrafts[currentReceiver.Id].message.Id,
		ReplyToken: replyDrafts[currentReceiver.Id].token,
	}
	sessionManager.CommandChannel <- msg
	textInput.SetText("")
}

// get the next message id to select (highlighted + offset)
func GetOffsetMsgId(curId string, offset int) string {
	if curRegions == nil || len(curRegions) == 0 {
		return ""
	}
	for idx, val := range curRegions {
		if val.Id == curId {
			arrPos := idx + offset
			if len(curRegions) > arrPos && arrPos >= 0 {
				return curRegions[arrPos].Id
			}
		}
	}
	if offset > 0 {
		return curRegions[0].Id
	} else {
		return curRegions[len(curRegions)-1].Id
	}
}

// resets the selection in the textView and scrolls it down
func ResetMsgSelection() {
	if len(textView.GetHighlights()) > 0 {
		textView.Highlight("")
	}
	textView.ScrollToEnd()
}

// prints text to the TextView
func PrintText(txt string) {
	fmt.Fprintln(textView, txt)
}

// prints an error to the TextView
func PrintError(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(textView, "["+config.Current().Colors.Negative+"]", err.Error(), "[-]")
}

// prints an error to the TextView
func PrintErrorMsg(text string, err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(textView, "["+config.Current().Colors.Negative+"]", text, err.Error(), "[-]")
}

// prints an image attachment to the TextView (by message id)
func PrintImage(path string) {
	var err error
	cmdParts := strings.Split(config.Current().General.ShowCommand, " ")
	cmdParts = append(cmdParts, path)
	var cmd *exec.Cmd
	size := len(cmdParts)
	if size > 1 {
		cmd = exec.Command(cmdParts[0], cmdParts[1:]...)
	} else if size > 0 {
		cmd = exec.Command(cmdParts[0])
	}
	var stdout io.ReadCloser
	if stdout, err = cmd.StdoutPipe(); err == nil {
		if err = cmd.Start(); err == nil {
			reader := bufio.NewReader(stdout)
			io.Copy(tview.ANSIWriter(textView), reader)
			return
		}
	}
	PrintError(err)
}

// updates the status bar
func UpdateStatusBar(statusInfo messages.SessionStatus) {
	out := " "
	if statusInfo.Connected {
		out += "[" + config.Current().Colors.Positive + "]online[-]"
	} else {
		out += "[" + config.Current().Colors.Negative + "]offline[-]"
	}
	out += " "
	out += "[::d] ("
	out += fmt.Sprint(statusInfo.BatteryCharge)
	out += "%"
	if statusInfo.BatteryLoading {
		out += " [" + config.Current().Colors.Positive + "]L[-]"
	} else {
		out += " [" + config.Current().Colors.Negative + "]l[-]"
	}
	if statusInfo.BatteryPowersave {
		out += " [" + config.Current().Colors.Negative + "]S[-]"
	} else {
		out += " [" + config.Current().Colors.Positive + "]s[-]"
	}
	out += ")[::-] "
	out += statusInfo.LastSeen
	infoBar.SetText(out)
	//infoBar.SetText("🔋: ??%")
}

// sets the current chat, loads text from storage to TextView
func SetDisplayedChat(wid messages.Chat) {
	//TODO: how to get chat to set
	currentReceiver = wid
	updateReplyBar()
	textView.Clear()
	textView.SetTitle(wid.Name)
	sessionManager.CommandChannel <- messages.Command{Name: "select", Params: []string{currentReceiver.Id}}
}

// get a string representation of all messages for chat
func getMessagesString(msgs []messages.Message) string {
	out := ""
	for _, msg := range msgs {
		out += getTextMessageString(&msg)
		out += "\n"
	}
	return out
}

// create a formatted string with regions based on message ID from a text message
// TODO: optimize, use Sprintf etc
func getTextMessageString(msg *messages.Message) string {
	colorMe := config.Current().Colors.ChatMe
	colorContact := config.Current().Colors.ChatContact
	out := ""
	text := tview.Escape(msg.Text)
	if msg.Forwarded {
		text = "[" + config.Current().Colors.ForwardedText + "]" + text + "[-]"
	}
	tim := time.Unix(int64(msg.Timestamp), 0)
	time := tim.Format("02-01-06 15:04:05")
	out += "[\""
	out += msg.Id
	out += "\"]"
	if msg.Reply != nil {
		name := strings.SplitN(msg.Reply.SenderID, "@", 2)[0]
		for _, original := range curRegions {
			if original.Id == msg.Reply.MessageID {
				name = original.ContactShort
				if original.FromMe {
					name = "Me"
				}
				break
			}
		}
		if name == "" {
			name = "Unknown"
		}
		out += "[aqua]│ " + tview.Escape(name) + ": " + tview.Escape(previewText(msg.Reply.Preview)) + "[-]\n"
	}
	if msg.FromMe { //msg from me
		out += "[-::d](" + time + ") [" + colorMe + "::b]Me: [-::-]" + text
	} else { // message from others
		out += "[-::d](" + time + ") [" + colorContact + "::b]" + msg.ContactShort + ": [-::-]" + text
	}
	out += "[\"\"]"
	return out
}

type UiHandler struct{}

func (u UiHandler) ClearHistory() {
	historyGeneration.Add(1)
	app.QueueUpdateDraw(func() {
		currentReceiver = messages.Chat{}
		curRegions = nil
		clear(replyDrafts)
		updateReplyBar()
		chatRoot.ClearChildren()
		textView.Clear()
		PrintHelp()
	})
}

func (u UiHandler) ReplySent(chatID, replyID string, token uint64) {
	generation := historyGeneration.Load()
	go app.QueueUpdateDraw(func() {
		if generation != historyGeneration.Load() {
			return
		}
		if draft, ok := replyDrafts[chatID]; ok && draft.message.Id == replyID && draft.token == token {
			delete(replyDrafts, chatID)
			if currentReceiver.Id == chatID {
				updateReplyBar()
			}
		}
	})
}

func cacheModal(text string, buttons ...string) int {
	result := make(chan int, 1)
	modal := tview.NewModal().SetText(text).AddButtons(buttons)
	modal.SetDoneFunc(func(index int, _ string) {
		messagePages.SwitchToPage("messages")
		messagePages.RemovePage("cache")
		app.SetFocus(textInput)
		result <- index
	})
	app.QueueUpdateDraw(func() {
		messagePages.AddAndSwitchToPage("cache", modal, true)
		app.SetFocus(modal)
	})
	return <-result
}

func (u UiHandler) ChooseCacheMode(allowMemoryOnly bool) messages.CacheMode {
	buttons := []string{"Encrypted", "Unencrypted"}
	if allowMemoryOnly {
		buttons = append(buttons, "Memory only")
	}
	buttons = append(buttons, "Cancel")
	switch cacheModal("Choose how to store message history on this computer.", buttons...) {
	case 0:
		switch cacheModal("Encrypted cache uses your OS credential store. Add a passphrase?", "OS key only", "Add passphrase", "Cancel") {
		case 0:
			return messages.CacheEncrypted
		case 1:
			return messages.CacheEncryptedPassphrase
		}
	case 1:
		return messages.CacheUnencrypted
	case 2:
		if allowMemoryOnly && u.ConfirmMemoryOnly() {
			return messages.CacheMemoryOnly
		}
	}
	return messages.CacheCancel
}

func (u UiHandler) ConfirmMemoryOnly() bool {
	return cacheModal("Keep messages only while the app is running? This deletes the existing message cache and all cache backups.", "Delete caches", "Cancel") == 0
}

func (u UiHandler) ConfirmResetAll() bool {
	return cacheModal("Reset the session, configuration, message cache and backups? Downloaded files are not deleted.", "Cancel", "Reset all") == 1
}

func (u UiHandler) ResetConfig() error {
	var err error
	app.QueueUpdateDraw(func() {
		if err = config.Reset(); err != nil {
			return
		}
		settings := config.Current()
		background := tcell.ColorNames[settings.Colors.Background]
		gridLayout.SetColumns(settings.Ui.ChatSidebarWidth, 0, settings.Ui.ChatSidebarWidth)
		gridLayout.SetBackgroundColor(background)
		gridLayout.SetBordersColor(tcell.ColorNames[settings.Colors.Borders])
		topBar.SetBackgroundColor(background)
		topBar.SetText("[::b] WhatsCLI " + VERSION + "  [-::d]" + settings.Keymap.EmojiPicker + " emojis | " + settings.General.CmdPrefix + "help or " + settings.Keymap.CommandHelp + " for help")
		infoBar.SetBackgroundColor(background)
		UpdateStatusBar(messages.SessionStatus{})
		textView.SetBackgroundColor(background)
		textView.SetTextColor(tcell.ColorNames[settings.Colors.Text])
		treeView.SetBackgroundColor(background)
		chatRoot.SetColor(tcell.ColorNames[settings.Colors.ListHeader])
		textInput.SetBackgroundColor(background)
		textInput.SetFieldBackgroundColor(tcell.ColorNames[settings.Colors.InputBackground])
		textInput.SetFieldTextColor(tcell.ColorNames[settings.Colors.InputText])
		replyBar.SetBackgroundColor(background)
		LoadShortcuts()
		textView.Clear()
		PrintHelp()
	})
	return err
}

func (u UiHandler) PromptCachePassphrase(confirm bool) (string, bool) {
	type answer struct {
		password string
		ok       bool
	}
	result := make(chan answer, 1)
	var password, repeated string
	status := tview.NewTextView()
	form := tview.NewForm()
	form.AddPasswordField("Cache passphrase", "", 30, '*', func(value string) { password = value })
	if confirm {
		form.AddPasswordField("Confirm passphrase", "", 30, '*', func(value string) { repeated = value })
	}
	finish := func(a answer) {
		messagePages.SwitchToPage("messages")
		messagePages.RemovePage("cache")
		app.SetFocus(textInput)
		result <- a
	}
	form.AddButton("Continue", func() {
		if password == "" || (confirm && password != repeated) {
			status.SetText("Enter a non-empty passphrase; confirmation must match.")
			return
		}
		finish(answer{password: password, ok: true})
	})
	form.AddButton("Cancel", func() { finish(answer{}) })
	form.SetCancelFunc(func() { finish(answer{}) })
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(status, 1, 0, false).
		AddItem(form, 0, 1, true)
	app.QueueUpdateDraw(func() {
		messagePages.AddAndSwitchToPage("cache", layout, true)
		app.SetFocus(form)
	})
	a := <-result
	return a.password, a.ok
}

func (u UiHandler) RecoverCache(err error) messages.CacheRecovery {
	text := "Cannot open message cache: " + err.Error() + "\nRetry, or create a new cache. Choose whether to keep or delete all old caches."
	switch cacheModal(text, "Retry", "New, keep old", "New, delete old", "Cancel") {
	case 0:
		return messages.CacheRecoveryRetry
	case 1:
		return messages.CacheRecoveryKeep
	case 2:
		return messages.CacheRecoveryDelete
	default:
		return messages.CacheRecoveryCancel
	}
}

func (u UiHandler) NewMessage(msg messages.Message) {
	generation := historyGeneration.Load()
	//TODO: its stupid to "go" this as its supposed to run
	//on the ui thread anyway. But QueueUpdate blocks...?
	go app.QueueUpdateDraw(func() {
		if generation != historyGeneration.Load() {
			return
		}
		curRegions = append(curRegions, msg)
		PrintText(getTextMessageString(&msg))
	})
}

func (u UiHandler) NewScreen(msgs []messages.Message) {
	generation := historyGeneration.Load()
	go app.QueueUpdateDraw(func() {
		if generation != historyGeneration.Load() {
			return
		}
		textView.Clear()
		curRegions = msgs
		screen := getMessagesString(msgs)
		textView.SetText(screen)
		if screen == "" {
			if currentReceiver.Id == "" {
				PrintHelp()
			} else {
				PrintText("[::d] ~~~ no messages, press " + config.Current().Keymap.CommandBacklog + " to load backlog if available ~~~[::-]")
			}
		}
	})
}

// loads the chat data from storage to the TreeView
func (u UiHandler) SetChats(ids []messages.Chat) {
	generation := historyGeneration.Load()
	go app.QueueUpdateDraw(func() {
		if generation != historyGeneration.Load() {
			return
		}
		chatRoot.ClearChildren()
		oldId := currentReceiver.Id
		for _, element := range ids {
			name := element.Name
			if name == "" {
				name = strings.TrimSuffix(strings.TrimSuffix(element.Id, messages.GROUPSUFFIX), messages.CONTACTSUFFIX)
			}
			if element.Unread > 0 {
				name += " ([" + config.Current().Colors.UnreadCount + "]" + fmt.Sprint(element.Unread) + "[-])"
				//tim := time.Unix(element.LastMessage, 0)
				//sin := time.Since(tim)
				//since := fmt.Sprintf("%s", sin)
				//time := tim.Format("02-01-06 15:04:05")
				//name += since
			}
			node := tview.NewTreeNode(name).
				SetReference(element).
				SetSelectable(true)
			if element.IsGroup {
				node.SetColor(tcell.ColorNames[config.Current().Colors.ListGroup])
			} else {
				node.SetColor(tcell.ColorNames[config.Current().Colors.ListContact])
			}
			// store new currentReceiver, else the selection on the left goes off
			if element.Id == oldId {
				currentReceiver = element
			}
			chatRoot.AddChild(node)
			if element.Id == currentReceiver.Id {
				treeView.SetCurrentNode(node)
			}
		}
	})
}

func (u UiHandler) PrintError(err error) {
	PrintError(err)
}

func (u UiHandler) PrintText(msg string) {
	PrintText(msg)
}

func (u UiHandler) PrintFile(path string) {
	go app.QueueUpdateDraw(func() {
		PrintImage(path)
	})
}

func (u UiHandler) OpenFile(path string) {
	open.Run(path)
}

func (u UiHandler) SetStatus(status messages.SessionStatus) {
	go app.QueueUpdateDraw(func() {
		UpdateStatusBar(status)
	})
}

func (u UiHandler) ShowQRWaiting() {
	app.QueueUpdateDraw(func() {
		if messagePages.HasPage("emoji") {
			messagePages.RemovePage("emoji")
			app.SetFocus(textInput)
		}
		messagePages.AddAndSwitchToPage("qr", qrcode.NewWaitingView(), true)
	})
}

func (u UiHandler) ShowQRCode(code string) error {
	view, err := qrcode.NewView(code)
	if err != nil {
		return err
	}
	app.QueueUpdateDraw(func() {
		messagePages.AddAndSwitchToPage("qr", view, true)
	})
	return nil
}

func (u UiHandler) HideQRCode() {
	app.QueueUpdateDraw(func() {
		if messagePages.HasPage("qr") {
			messagePages.SwitchToPage("messages")
			messagePages.RemovePage("qr")
		}
	})
}

func (u UiHandler) GetWriter() io.Writer {
	return textView
}
