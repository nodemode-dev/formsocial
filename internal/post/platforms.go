package post

import "github.com/nodemode-dev/formsocial/internal/contract"

type counter int

const (
	countRunes counter = iota
	countX
	countUTF16
	countBytes
	countThreads
	countGraphemes
)

type platform struct {
	spec       contract.PlatformSpec
	titleLimit int
	counter    counter
}

var allAspects = []string{"4x5", "9x16", "16x9"}

var platforms = []platform{
	{
		spec:    contract.PlatformSpec{ID: "x", Name: "X", TextLimit: 280, LinkCost: 23, Aspects: []string{"4x5", "9x16", "16x9"}, Handle: "@nodemode_ai", URL: "https://x.com/nodemode_ai", Posting: "api or compose link"},
		counter: countX,
	},
	{
		spec:       contract.PlatformSpec{ID: "youtube", Name: "YouTube", TextLimit: 5000, Aspects: []string{"9x16", "16x9"}, Handle: "@GetFormAI", URL: "https://www.youtube.com/@GetFormAI", Posting: "api"},
		titleLimit: 100,
		counter:    countBytes,
	},
	{
		spec:    contract.PlatformSpec{ID: "instagram", Name: "Instagram", TextLimit: 2200, Aspects: []string{"4x5", "9x16"}, Handle: "nodemode.ai", URL: "https://www.instagram.com/nodemode.ai/", Posting: "api"},
		counter: countRunes,
	},
	{
		spec:    contract.PlatformSpec{ID: "threads", Name: "Threads", TextLimit: 500, Aspects: []string{"4x5", "9x16"}, Handle: "@nodemode.ai", URL: "https://www.threads.com/@nodemode.ai", Posting: "api"},
		counter: countThreads,
	},
	{
		spec:    contract.PlatformSpec{ID: "tiktok", Name: "TikTok", TextLimit: 2200, Aspects: []string{"9x16"}, Handle: "@nodemode_ai", URL: "https://www.tiktok.com/@nodemode_ai", Posting: "hand-off only"},
		counter: countUTF16,
	},
	{
		spec:       contract.PlatformSpec{ID: "reddit", Name: "Reddit", TextLimit: 40000, Aspects: []string{"16x9", "4x5"}, Handle: "r/FormAI", URL: "https://www.reddit.com/r/FormAI/", Posting: "api, text or link only"},
		titleLimit: 300,
		counter:    countRunes,
	},
	{
		spec:    contract.PlatformSpec{ID: "discord", Name: "Discord", TextLimit: 2000, Aspects: allAspects, URL: "https://discord.gg/uXqSJevSd", Posting: "channel webhook"},
		counter: countRunes,
	},
	{
		spec:    contract.PlatformSpec{ID: "bluesky", Name: "Bluesky", TextLimit: 300, Aspects: []string{"4x5", "9x16", "16x9"}, Posting: "api"},
		counter: countGraphemes,
	},
}

func lookup(id string) (platform, bool) {
	for _, p := range platforms {
		if p.spec.ID == id {
			return p, true
		}
	}
	return platform{}, false
}

func Specs() []contract.PlatformSpec {
	out := make([]contract.PlatformSpec, 0, len(platforms))
	for _, p := range platforms {
		s := p.spec
		s.Aspects = append([]string{}, s.Aspects...)
		out = append(out, s)
	}
	return out
}

func TitleLimit(id string) int {
	p, _ := lookup(id)
	return p.titleLimit
}
