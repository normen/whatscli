package config

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sync/atomic"

	"github.com/adrg/xdg"
	"gopkg.in/ini.v1"
)

var configFilePath string
var cfg *ini.File

type IniFile struct {
	*General
	*Keymap
	*Ui
	*Colors
}

type General struct {
	DownloadPath        string
	PreviewPath         string
	CmdPrefix           string
	ShowCommand         string
	EnableNotifications bool
	UseTerminalBell     bool
	NotificationTimeout int64
	BacklogMsgQuantity  int
}

type Keymap struct {
	SwitchPanels    string
	FocusMessages   string
	FocusInput      string
	FocusChats      string
	EmojiPicker     string
	Copyuser        string
	Pasteuser       string
	CommandBacklog  string
	CommandRead     string
	CommandConnect  string
	CommandQuit     string
	CommandHelp     string
	MessageDownload string
	MessageOpen     string
	MessageShow     string
	MessageUrl      string
	MessageInfo     string
	MessageRevoke   string
	MessageReply    string
	MessageJump     string
}

type Ui struct {
	ChatSidebarWidth int
}

type Colors struct {
	Background      string
	Text            string
	ForwardedText   string
	ListHeader      string
	ListContact     string
	ListGroup       string
	ChatContact     string
	ChatMe          string
	Borders         string
	InputBackground string
	InputText       string
	UnreadCount     string
	Positive        string
	Negative        string
}

var current atomic.Pointer[IniFile]

func defaults() IniFile {
	return IniFile{
		&General{
			DownloadPath:        GetHomeDir() + "Downloads",
			PreviewPath:         GetHomeDir() + "Downloads",
			CmdPrefix:           "/",
			ShowCommand:         "jp2a --color",
			EnableNotifications: false,
			UseTerminalBell:     false,
			NotificationTimeout: 60,
			BacklogMsgQuantity:  10,
		},
		&Keymap{
			SwitchPanels:    "Tab",
			FocusMessages:   "Ctrl+w",
			FocusInput:      "Ctrl+Space",
			FocusChats:      "Ctrl+g",
			EmojiPicker:     "Ctrl+e",
			CommandBacklog:  "Ctrl+b",
			CommandRead:     "Ctrl+n",
			Copyuser:        "Ctrl+c",
			Pasteuser:       "Ctrl+v",
			CommandConnect:  "Ctrl+r",
			CommandQuit:     "Ctrl+q",
			CommandHelp:     "Ctrl+?",
			MessageDownload: "d",
			MessageInfo:     "i",
			MessageOpen:     "o",
			MessageUrl:      "u",
			MessageRevoke:   "Delete",
			MessageReply:    "r",
			MessageJump:     "p",
			MessageShow:     "s",
		},
		&Ui{
			ChatSidebarWidth: 30,
		},
		&Colors{
			Background:      "black",
			Text:            "white",
			ForwardedText:   "purple",
			ListHeader:      "yellow",
			ListContact:     "green",
			ListGroup:       "blue",
			ChatContact:     "green",
			ChatMe:          "blue",
			Borders:         "white",
			InputBackground: "blue",
			InputText:       "white",
			UnreadCount:     "yellow",
			Positive:        "green",
			Negative:        "red",
		},
	}
}

func init() {
	config := defaults()
	current.Store(&config)
}

func Current() *IniFile {
	return current.Load()
}

func Reset() error {
	if configFilePath == "" {
		return fmt.Errorf("configuration path is not initialized")
	}
	config := defaults()
	cfg := ini.Empty()
	if err := ini.ReflectFromWithMapper(cfg, &config, ini.TitleUnderscore); err != nil {
		return fmt.Errorf("failed to prepare default configuration: %w", err)
	}
	file, err := os.CreateTemp(filepath.Dir(configFilePath), ".whatscli-config-*")
	if err != nil {
		return fmt.Errorf("failed to prepare default configuration: %w", err)
	}
	_, writeErr := cfg.WriteTo(file)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(fmt.Errorf("failed to write default configuration: %w", err), os.Remove(file.Name()))
	}
	if err := os.Rename(file.Name(), configFilePath); err != nil {
		return errors.Join(fmt.Errorf("failed to replace configuration: %w", err), os.Remove(file.Name()))
	}
	current.Store(&config)
	return nil
}

func InitConfig() {
	config := defaults()
	var err error
	if configFilePath, err = xdg.ConfigFile("whatscli/whatscli.config"); err == nil {
		// add any new values
		var cfg *ini.File
		if cfg, err = ini.Load(configFilePath); err == nil {
			cfg.NameMapper = ini.TitleUnderscore
			cfg.ValueMapper = os.ExpandEnv
			if section, err := cfg.GetSection("general"); err == nil {
				section.MapTo(&config.General)
			}
			if section, err := cfg.GetSection("keymap"); err == nil {
				section.MapTo(&config.Keymap)
			}
			if section, err := cfg.GetSection("ui"); err == nil {
				section.MapTo(&config.Ui)
			}
			if section, err := cfg.GetSection("colors"); err == nil {
				section.MapTo(&config.Colors)
			}
			//TODO: only save if changes
			//newCfg := ini.Empty()
			//if err = ini.ReflectFromWithMapper(newCfg, &Config, ini.TitleUnderscore); err == nil {
			//err = newCfg.SaveTo(configFilePath)
			//}
		} else {
			cfg = ini.Empty()
			cfg.NameMapper = ini.TitleUnderscore
			cfg.ValueMapper = os.ExpandEnv
			if err = ini.ReflectFromWithMapper(cfg, &config, ini.TitleUnderscore); err == nil {
				err = cfg.SaveTo(configFilePath)
			}
		}
	}
	if err != nil {
		fmt.Print(err.Error())
	}
	current.Store(&config)
}

func GetConfigFilePath() string {
	return configFilePath
}

func GetSessionFilePath() string {
	if sessionFilePath, err := xdg.ConfigFile("whatscli/session"); err == nil {
		return sessionFilePath
	}
	return GetHomeDir() + ".whatscli.session"
}

// gets the OS home dir with a path separator at the end
func GetHomeDir() string {
	usr, err := user.Current()
	if err != nil {
	}
	return usr.HomeDir + string(os.PathSeparator)
}
