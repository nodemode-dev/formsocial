package config

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type Var struct {
	Name    string
	Default string
	Secret  bool
	Help    string
}

var Vars = []Var{
	{Name: "FORMSOCIAL_ADDR", Default: "127.0.0.1:8790", Help: "address the server listens on"},
	{Name: "FORMSOCIAL_DATA", Default: "data", Help: "folder for the database, media and the key file"},
	{Name: "FORMSOCIAL_KEY_FILE", Help: "an older FormSocial's key file (default secret.key in the data folder), read once to move its secrets into the key store, then removed"},
	{Name: "FORMSOCIAL_PUBLIC_URL", Help: "public https address of this server, for platforms that fetch media by link"},
	{Name: "FORMSOCIAL_FFMPEG", Default: "ffmpeg", Help: "ffmpeg program used to mix and mux"},
	{Name: "FORMSOCIAL_FFPROBE", Default: "ffprobe", Help: "ffprobe program used to read media facts"},
	{Name: "FORMSOCIAL_OLLAMA", Default: "http://127.0.0.1:11434", Help: "address of a local Ollama server"},
	{Name: "ELEVENLABS_API_KEY", Secret: true, Help: "ElevenLabs key; a key stored in settings wins over this"},
	{Name: "ELEVENLABS_BASE", Default: "https://api.elevenlabs.io", Help: "ElevenLabs base address"},
	{Name: "FORMSOCIAL_DESKTOP", Help: "set to 1 by the desktop app for the server it starts: the server makes a key that signs the app's window in once, and stays on this computer. Leave unset"},
	{Name: "FORMSOCIAL_KEY_PIPE", Help: "set to 1 by the Android app only: the server reads the key store's data key from the first line of standard input. Leave unset"},
}

const WindowKeyLine = "formsocial-window-key: "

const ReadyLine = "formsocial desktop ready http://"

type Config struct {
	Addr          string
	DataDir       string
	KeyFile       string
	PublicURL     string
	FFmpeg        string
	FFprobe       string
	Ollama        string
	ElevenLabsKey string
	ElevenLabsURL string
	DesktopKey    string
	KeyPipe       bool
}

func (c Config) Desktop() bool { return c.DesktopKey != "" }

func windowKey() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func value(name string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	for _, item := range Vars {
		if item.Name == name {
			return item.Default
		}
	}
	return ""
}

func Load() (Config, error) {
	data, err := filepath.Abs(value("FORMSOCIAL_DATA"))
	if err != nil {
		return Config{}, err
	}
	c := Config{
		Addr:          value("FORMSOCIAL_ADDR"),
		DataDir:       data,
		KeyFile:       value("FORMSOCIAL_KEY_FILE"),
		PublicURL:     strings.TrimRight(value("FORMSOCIAL_PUBLIC_URL"), "/"),
		FFmpeg:        value("FORMSOCIAL_FFMPEG"),
		FFprobe:       value("FORMSOCIAL_FFPROBE"),
		Ollama:        strings.TrimRight(value("FORMSOCIAL_OLLAMA"), "/"),
		ElevenLabsKey: value("ELEVENLABS_API_KEY"),
		ElevenLabsURL: strings.TrimRight(value("ELEVENLABS_BASE"), "/"),
	}
	if c.KeyFile == "" {
		c.KeyFile = filepath.Join(c.DataDir, "secret.key")
	}
	if value("FORMSOCIAL_DESKTOP") == "1" {
		host, _, err := net.SplitHostPort(c.Addr)
		if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
			return c, errors.New("FORMSOCIAL_DESKTOP needs FORMSOCIAL_ADDR on this computer, such as 127.0.0.1:8790")
		}
		c.DesktopKey = windowKey()
	}
	if value("FORMSOCIAL_KEY_PIPE") == "1" {
		if c.DesktopKey == "" {
			return c, errors.New("FORMSOCIAL_KEY_PIPE is only for the app that starts formsocial, together with FORMSOCIAL_DESKTOP=1")
		}
		c.KeyPipe = true
	}
	return c, nil
}

func (c Config) DBPath() string    { return filepath.Join(c.DataDir, "formsocial.db") }
func (c Config) MediaDir() string  { return filepath.Join(c.DataDir, "media") }
func (c Config) RenderDir() string { return filepath.Join(c.DataDir, "renders") }
func (c Config) AudioDir() string  { return filepath.Join(c.DataDir, "audio") }
