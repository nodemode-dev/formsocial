package config

import (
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
	{Name: "FORMSOCIAL_ADDR", Default: "127.0.0.1:8760", Help: "address the server listens on"},
	{Name: "FORMSOCIAL_DATA", Default: "data", Help: "folder for the database, media and the key file"},
	{Name: "FORMSOCIAL_KEY_FILE", Help: "file holding the 32 byte key that seals secrets; default is secret.key in the data folder"},
	{Name: "FORMSOCIAL_PUBLIC_URL", Help: "public https address of this server, for platforms that fetch media by link"},
	{Name: "FORMSOCIAL_FFMPEG", Default: "ffmpeg", Help: "ffmpeg program used to mix and mux"},
	{Name: "FORMSOCIAL_FFPROBE", Default: "ffprobe", Help: "ffprobe program used to read media facts"},
	{Name: "FORMSOCIAL_OLLAMA", Default: "http://127.0.0.1:11434", Help: "address of a local Ollama server"},
	{Name: "ELEVENLABS_API_KEY", Secret: true, Help: "ElevenLabs key; a key stored in settings wins over this"},
	{Name: "ELEVENLABS_BASE", Default: "https://api.elevenlabs.io", Help: "ElevenLabs base address"},
}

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
	return c, nil
}

func (c Config) DBPath() string    { return filepath.Join(c.DataDir, "formsocial.db") }
func (c Config) MediaDir() string  { return filepath.Join(c.DataDir, "media") }
func (c Config) RenderDir() string { return filepath.Join(c.DataDir, "renders") }
func (c Config) AudioDir() string  { return filepath.Join(c.DataDir, "audio") }
