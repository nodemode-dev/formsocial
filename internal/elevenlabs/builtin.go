package elevenlabs

import "github.com/nodemode-dev/formsocial/internal/contract"

func builtInModels() []contract.Model {
	return []contract.Model{
		{ID: "eleven_v4", Name: "Eleven v4", MaxCharacters: 100000, CanSpeak: true, CanSetSpeed: false},
		{ID: "eleven_v4_turbo", Name: "Eleven v4 Turbo", MaxCharacters: 100000, CanSpeak: true, CanSetSpeed: false},
		{ID: "eleven_v3", Name: "Eleven v3", MaxCharacters: 5000, CanSpeak: true, CanSetSpeed: true},
		{ID: "eleven_multilingual_v2", Name: "Eleven Multilingual v2", MaxCharacters: 10000, CanSpeak: true, CanSetSpeed: true},
		{ID: "eleven_flash_v2_5", Name: "Eleven Flash v2.5", MaxCharacters: 40000, CanSpeak: true, CanSetSpeed: true},
		{ID: "eleven_flash_v2", Name: "Eleven Flash v2", MaxCharacters: 30000, CanSpeak: true, CanSetSpeed: true},
	}
}
