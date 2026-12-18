# whatscli

A command line interface for WhatsApp, based on [go-whatsmeow](https://github.com/tulir/whatsmeow) and [tview](https://github.com/rivo/tview)

![whatscli-screenshot](/doc/screenshot.png?raw=true "WhatsCLI 0.6.5")

## Features

Things that work.

- Sending and receiving WhatsApp messages in a command line app
- Connects through the Web App API without a browser
- Uses QR code for simple setup
- Allows downloading and opening image/video/audio/document attachments
- Allows sending images, video, audio and documents
- Allows color customization
- Allows basic group management
- Supports desktop notifications
- Binaries for Windows, Mac, Linux and RaspBerry Pi

### Caveats

Heres some things you might expect to work that don't. Plus some other things I should mention.

- Message history depends on what WhatsApp syncs to companion devices and may require `/backlog`
- No automation of messages, no sending of messages through shell commands
- Meta obviously doesn't endorse or like these kinds of apps and they're likely to break when WhatsApp changes stuff in their web app

## Similar Apps

Similar but more features:
- [Nchat](https://github.com/d99kris/nchat)

## Installation

How to get it running and how to use it

### Latest Release

Always fresh, always up to date.

- Download a release
- Put the binary in your PATH (optional)
- Run with `whatscli` (or double-click)
- Scan the QR code with WhatsApp on your phone (resize shell or change font size to see whole code)

### Package Managers

Some ways to install via package managers are supported but the installed version might be out of date.

#### MacOS (homebrew)

- `brew install normen/tap/whatscli`

#### Arch Linux (AUR)

- `https://aur.archlinux.org/packages/whatscli/`

## Usage

Most information, all commands and key bindings are availabe through the in-app help, simply type `/help` and/or `/commands`.

### Login

When starting up, whatscli will immediately try to connect to the WhatsApp server to log in. Keep your phone ready to scan the appearing QR code in WhatsApp on your Phone. If you don't manage to scan the code quick enough just restart the application. If you can not see the whole QR code, reduce the font size of your terminal or increase the window size.

The QR code appears in the outlined messages pane and resizes automatically. If it does not fit, enlarge the window or reduce the terminal font size.

After scanning the QR code the chats should be populated. After you have done this once, whatscli will be able to log into WhatsApp automatically on start. To log out of WhapsApp completely type `/logout`.

### Chat history and cache

Chats are sorted by their most recent sent or received message. The app restores cached history on startup and requests missing history in the background for the 10 most recent chats. It aims for the configured `backlog_msg_quantity` messages per chat (default 10); it does not mark those chats as read. WhatsApp controls the history available to linked devices, and older messages can only be requested once an initial message is available as an anchor.

On first startup, choose memory-only history, an unencrypted cache, or an encrypted cache protected by an OS credential-store key. Memory-only history is lost when the app exits. Encrypted caches can also use a passphrase, which is required on every startup. If the credential store is unavailable, encryption fails rather than falling back to unencrypted storage.

The WhatsApp session database serializes this app's database operations and waits briefly for external SQLite locks. Avoid running multiple WhatsCLI instances using the same session database.

Use `/cacheoff` to switch to memory-only mode and delete the existing message cache and its backups, or `/cacheon` to store the current history again. The choice persists across restarts. Memory-only mode does not delete the separate WhatsApp session database or downloaded attachments.

If a cache cannot be unlocked, you can retry or create a fresh cache and choose whether to keep or delete previous caches. Kept backups and their keys remain on the device until deleted. `/logout` and `/reset` delete the active message cache and its backups; deletion errors are reported.

Use `/reset -a` to reset the session, message cache and backups, cache preference, and configuration after confirmation. Default settings take effect immediately; downloaded attachments are not deleted. Plain `/reset` keeps the configuration and cache preference.

Cached history is bound to the WhatsApp account ID in the session database. A cache for another account, or an older cache with history but no account identity, is not restored; choose to create a fresh cache and keep the old cache as a backup if you want to preserve it. If the session database is missing while cached chats remain, restore it or use `/reset` before linking another account.

Encryption applies to the message cache only. The separate WhatsApp session database, downloaded attachments, and other local files are not encrypted by this option. Deleting a cache does not guarantee secure erasure from the disk.

### Messaging / Commands

Select a chat on the left and start typing in the input field at the bottom to send messages. Use `Tab` to cycle through the input, chat list and messages pane.

Press `Ctrl+E` to open the emoji picker, type to search, then press `Enter` to insert an emoji or `Esc` to cancel. Use `Ctrl+G` to focus the chats panel. These shortcuts can be changed in the configuration.

For issuing commands the same input field is used. By default commands are prefixed with `/`. You can for example use the `/sendimage /path/to/file.jpg` command to send images, see `/help` for more commands.

When paths are given for commands you don't need to surround the path in quotes, even if it contains spaces. Also don't prefix spaces with backslashes (as the copy-paste function of MacOS does for example).

### Messages

When pressing `Ctrl-w` (default mapping) you enter "message selection mode" which allows selecting a single message and performing operations on them. For example pressing `o` while a message is selected allows opening any attachments through an external application.

Select a message and press `r` (default) to reply. A preview appears above the input; type a message or use an attachment command to send the reply. Press `Esc` in the input to cancel the reply without clearing your text. Pending replies are kept separately when switching chats.

Replies show a compact quote above the message. Select a reply and press `p` (default) to jump to the original if it is loaded; otherwise the embedded quote is shown when available. Press `Delete` (default) on a selected message to revoke it. Configure these keys as `message_reply`, `message_jump` and `message_revoke` under `[keymap]`; choose distinct keys that do not conflict with other shortcuts. If an older configuration uses `r` for `message_revoke`, change it to `Delete` or another unused key.

#### Image display

You can display images in whatscli using external programs that convert the image to UTF characters. I found that `jp2a` works well for jpeg images, it is available through package managers on most systems. However the "image quality" leaves a lot to be desired. The [PIXterm](https://github.com/eliukblau/pixterm) app allows displaying true-color versions of the images which are quite recognizable already.

To configure the used command and its parameters edit the `show_command` parameter in `whatscli.config`, see `/help` for the config file location.

#### Copy-Pasting User IDs

Some commands such as the `/add` and `/remove` require a "user id" as their input. You can copy the user ID of a selected chat or a selected message to the clipboard with `Ctrl-c` (default mapping) and easily append them to the current input using `Ctrl-v`.

### Notifications

The app supports basic desktop notifications through the `gen2brain/beeep` library, to enable it set `enable_notifications = true` in `whatscli.config`. Set `use_terminal_bell = true` to ring your terminal's bell instead of sending a desktop notification.

### Configuration

Most key bindings, colors and other options can be configured in the `whatscli.config` file, the `/help` command shows its location.

## Development

This app started as my first attempt at writing something in go. Some areas that are marked with `TODO` can still be improved but work mostly. If you want to contribute features or improve the code thats great, send a PR and we can discuss.

### Building

Using a recent version of go, building should be straightforward. Either use `go build`, `go run` etc. or use the included Makefile.

### Structure Overview

The `main.go` contains most UI elements which are based around a tview app running on the main routine. It uses a keymap configuration based on the tslocum/cbind library. Apart from that it mostly manages the selection of messages in the current chat as well as displaying the messages and chat list that the session manager sends.

The `messages/session_manager.go` runs a separate go routine to receive messages from the `go-whatsmeow` library which in turn runs the websocket connection to the WhatsApp server. The session manager receives the messages from `go-whatsmeow` and the commands from the UI via channels that it drains on its main routine. It then updates the UI accordingly using the `UiMessageHandler` interface. This ensures "thread safe" management of the connection and data while both UI and network connection run separately.

The `storage` package manages the in-memory message database, persistent cache lifecycle, and WhatsApp session database. The `cache` package implements encrypted and unencrypted cache files, and `model` contains types shared by messages and storage.

In `messages/messages.go` the interfaces and aliases used for communication are kept. Reply handling remains in `messages/reply.go`.

The `config/settings.go` keeps a singleton `Config` struct with the config that is loaded via the gopkg.in/ini.v1 library when the app starts. This makes it easy to quickly add new configuration items with default values that can be used across the app.

## License

This software is released under MIT license. Remember that this gives you all freedom except for slapping your name on it.
