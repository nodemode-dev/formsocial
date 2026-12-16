package agentrun

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/nodemode-dev/formsocial/internal/providers"
)

const maxMessages = 200

type Part struct {
	Kind   string `json:"kind"`
	Text   string `json:"text,omitempty"`
	ID     string `json:"id,omitempty"`
	Name   string `json:"name,omitempty"`
	Input  string `json:"input,omitempty"`
	Status string `json:"status,omitempty"`
}

type Meta struct {
	Seconds      float64  `json:"seconds"`
	Turns        *int     `json:"turns,omitempty"`
	CostUSD      *float64 `json:"cost_usd,omitempty"`
	InputTokens  int      `json:"input_tokens"`
	OutputTokens int      `json:"output_tokens"`
}

type Message struct {
	Role  string `json:"role"`
	Text  string `json:"text,omitempty"`
	Note  string `json:"note,omitempty"`
	Parts []Part `json:"parts,omitempty"`
	Error string `json:"error,omitempty"`
	Meta  *Meta  `json:"meta,omitempty"`
}

type Usage struct {
	Input   int     `json:"input"`
	Output  int     `json:"output"`
	CostUSD float64 `json:"cost_usd"`
	Context int     `json:"context"`
	Window  int     `json:"window"`
	Model   string  `json:"model"`
}

type ChatState struct {
	Busy     bool      `json:"busy"`
	Turn     int       `json:"turn"`
	Session  string    `json:"session"`
	Messages []Message `json:"messages"`
	Live     *Message  `json:"live,omitempty"`
	Usage    Usage     `json:"usage"`
}

type Event struct {
	Kind string
	Data map[string]any
}

type Chat struct {
	mu        sync.Mutex
	state     ChatState
	history   []ollamaMessage
	turns     []providers.Message
	stop      func()
	cancelled bool
	subs      map[chan Event]struct{}
}

type Chats struct {
	mu    sync.Mutex
	users map[string]*Chat
}

func newChats() *Chats { return &Chats{users: map[string]*Chat{}} }

func (c *Chats) Of(user string) *Chat {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := c.users[user]
	if ch == nil {
		ch = &Chat{state: ChatState{Messages: []Message{}}}
		c.users[user] = ch
	}
	return ch
}

func (c *Chats) cancelAll() {
	c.mu.Lock()
	all := make([]*Chat, 0, len(c.users))
	for _, ch := range c.users {
		all = append(all, ch)
	}
	c.mu.Unlock()
	for _, ch := range all {
		ch.Cancel()
	}
}

func (c *Chat) Subscribe() (chan Event, ChatState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.subs == nil {
		c.subs = map[chan Event]struct{}{}
	}
	ch := make(chan Event, 512)
	c.subs[ch] = struct{}{}
	out := c.state
	out.Messages = append([]Message{}, c.state.Messages...)
	return ch, out
}

func (c *Chat) Unsubscribe(ch chan Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.subs, ch)
}

func (c *Chat) Fan(kind string, data map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- Event{kind, data}:
		default:
		}
	}
}

func (c *Chat) setLive(m *Message) {
	cp := Message{Role: m.Role, Parts: append([]Part{}, m.Parts...)}
	c.mu.Lock()
	c.state.Live = &cp
	c.mu.Unlock()
}

func (c *Chat) Snapshot() ChatState {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.state
	out.Messages = append([]Message{}, c.state.Messages...)
	return out
}

func (c *Chat) Busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Busy
}

func (c *Chat) begin(text, note string) (session string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state.Busy {
		return "", false
	}
	c.state.Busy = true
	c.state.Turn++
	c.state.Messages = append(c.state.Messages, Message{Role: "user", Text: text, Note: note})
	return c.state.Session, true
}

func (c *Chat) setStop(fn func()) {
	c.mu.Lock()
	c.stop = fn
	c.mu.Unlock()
}

func (c *Chat) Cancel() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stop == nil {
		return false
	}
	c.cancelled = true
	c.stop()
	return true
}

func (c *Chat) Reset() {
	c.Cancel()
	c.mu.Lock()
	c.state = ChatState{Messages: []Message{}, Turn: c.state.Turn + 1}
	c.history = nil
	c.turns = nil
	c.mu.Unlock()
	c.Fan("reset", map[string]any{})
}

func (c *Chat) finish(reply Message, started time.Time, meta *Meta, send Emit) {
	meta.Seconds = float64(time.Since(started).Milliseconds()/100) / 10
	reply.Meta = meta
	for i := range reply.Parts {
		if reply.Parts[i].Status == "running" {
			reply.Parts[i].Status = "done"
		}
	}
	c.mu.Lock()
	c.state.Messages = append(c.state.Messages, reply)
	if n := len(c.state.Messages); n > maxMessages {
		c.state.Messages = c.state.Messages[n-maxMessages:]
	}
	c.state.Busy = false
	c.state.Live = nil
	c.stop = nil
	c.cancelled = false
	us := c.state.Usage
	c.mu.Unlock()
	send("done", map[string]any{"error": reply.Error, "meta": meta, "usage": us})
}

func (c *Chat) wasCancelled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancelled
}

type Emit func(kind string, data map[string]any)

func toolName(n string) string {
	if strings.HasPrefix(n, "mcp__") {
		parts := strings.Split(n, "__")
		return parts[len(parts)-1]
	}
	return n
}

func brief(v any) string {
	var s string
	if str, ok := v.(string); ok {
		s = str
	} else {
		raw, _ := json.Marshal(v)
		s = string(raw)
	}
	if r := []rune(s); len(r) > 160 {
		return string(r[:157]) + "..."
	}
	return s
}

func (r *Message) addText(t string) {
	if n := len(r.Parts); n == 0 || r.Parts[n-1].Kind != "text" {
		r.Parts = append(r.Parts, Part{Kind: "text"})
	}
	r.Parts[len(r.Parts)-1].Text += t
}

func (r *Message) setTool(id, status string) bool {
	hit := false
	for i := range r.Parts {
		if r.Parts[i].Kind == "tool" && r.Parts[i].ID == id {
			r.Parts[i].Status = status
			hit = true
		}
	}
	return hit
}
