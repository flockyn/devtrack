package fixtures

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TelegramMessage is a message sent through the fake Telegram Bot API.
type TelegramMessage struct {
	ID      int
	ChatID  int64
	Text    string
	Buttons []TelegramButton
}

// TelegramButton is an inline keyboard button of a sent message.
type TelegramButton struct {
	Text string
	Data string
}

// Telegram is a fake Telegram Bot API for one bot token. It records sent
// messages and answered callback queries, and serves queued button presses
// and user messages to getUpdates, holding a long poll until one is queued.
type Telegram struct {
	URL string // the base URL, without the /bot<token> part

	token    string
	mu       sync.Mutex
	sent     []TelegramMessage
	updates  []telegramUpdate
	nextID   int
	answered []string
	press    string
	failure  string
	wake     chan struct{}
}

type telegramUpdate struct {
	ID            int              `json:"update_id"`
	Message       *telegramMessage `json:"message,omitempty"`
	CallbackQuery *struct {
		ID      string          `json:"id"`
		Data    string          `json:"data"`
		Message telegramMessage `json:"message"`
	} `json:"callback_query,omitempty"`
}

type telegramMessage struct {
	ID   int    `json:"message_id"`
	Text string `json:"text,omitempty"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

// NewTelegram starts a fake Bot API that accepts token, closed when t ends.
func NewTelegram(t testing.TB, token string) *Telegram {
	t.Helper()
	f := &Telegram{token: token, wake: make(chan struct{})}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

// Sent returns the messages sent so far, in order.
func (f *Telegram) Sent() []TelegramMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TelegramMessage(nil), f.sent...)
}

// Answered returns the ids of the callback queries answered so far.
func (f *Telegram) Answered() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.answered...)
}

// PressOnAsk makes the fake press the button with data on every message
// sent with buttons from now on.
func (f *Telegram) PressOnAsk(data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.press = data
}

// Press queues a press of the button with data on the message with id.
func (f *Telegram) Press(id int, data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.sent {
		if m.ID == id {
			f.queuePress(m, data)
		}
	}
}

// Fail makes every following call fail with description.
func (f *Telegram) Fail(description string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failure = description
}

// Say queues a message with text from the user in chat, such as a command.
func (f *Telegram) Say(chat int64, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	m := &telegramMessage{ID: f.nextID, Text: text}
	m.Chat.ID = chat
	f.queue(telegramUpdate{ID: 1000 + f.nextID, Message: m})
}

// queuePress queues a callback query for m. The caller holds f.mu.
func (f *Telegram) queuePress(m TelegramMessage, data string) {
	f.nextID++
	u := telegramUpdate{ID: 1000 + f.nextID}
	u.CallbackQuery = &struct {
		ID      string          `json:"id"`
		Data    string          `json:"data"`
		Message telegramMessage `json:"message"`
	}{ID: fmt.Sprintf("cb%d", f.nextID), Data: data}
	u.CallbackQuery.Message.ID = m.ID
	u.CallbackQuery.Message.Chat.ID = m.ChatID
	f.queue(u)
}

// queue adds u and wakes waiting long polls. The caller holds f.mu.
func (f *Telegram) queue(u telegramUpdate) {
	f.updates = append(f.updates, u)
	close(f.wake)
	f.wake = make(chan struct{})
}

func (f *Telegram) serve(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+f.token+"/")
	if !ok {
		fail(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	f.mu.Lock()
	failure := f.failure
	f.mu.Unlock()
	if failure != "" {
		fail(w, http.StatusBadRequest, failure)
		return
	}
	var in struct {
		ChatID      int64  `json:"chat_id"`
		Text        string `json:"text"`
		ReplyMarkup struct {
			InlineKeyboard [][]struct {
				Text         string `json:"text"`
				CallbackData string `json:"callback_data"`
			} `json:"inline_keyboard"`
		} `json:"reply_markup"`
		Offset          int    `json:"offset"`
		Timeout         int    `json:"timeout"`
		CallbackQueryID string `json:"callback_query_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	switch method {
	case "sendMessage":
		f.mu.Lock()
		f.nextID++
		m := TelegramMessage{ID: f.nextID, ChatID: in.ChatID, Text: in.Text}
		for _, row := range in.ReplyMarkup.InlineKeyboard {
			for _, b := range row {
				m.Buttons = append(m.Buttons, TelegramButton{Text: b.Text, Data: b.CallbackData})
			}
		}
		f.sent = append(f.sent, m)
		if f.press != "" && len(m.Buttons) > 0 {
			f.queuePress(m, f.press)
		}
		f.mu.Unlock()
		reply(w, http.StatusOK, map[string]any{"ok": true, "result": map[string]any{"message_id": m.ID}})
	case "getUpdates":
		reply(w, http.StatusOK, map[string]any{"ok": true, "result": f.poll(r, in.Offset, in.Timeout)})
	case "answerCallbackQuery":
		f.mu.Lock()
		f.answered = append(f.answered, in.CallbackQueryID)
		f.mu.Unlock()
		reply(w, http.StatusOK, map[string]any{"ok": true, "result": true})
	default:
		fail(w, http.StatusNotFound, "Not Found")
	}
}

// poll drops the updates before offset and returns the rest, waiting up to
// timeout seconds for one when there are none.
func (f *Telegram) poll(r *http.Request, offset, timeout int) []telegramUpdate {
	deadline := time.After(time.Duration(timeout) * time.Second)
	for {
		f.mu.Lock()
		kept := f.updates[:0]
		for _, u := range f.updates {
			if u.ID >= offset {
				kept = append(kept, u)
			}
		}
		f.updates = kept
		out := append([]telegramUpdate{}, kept...)
		wake := f.wake
		f.mu.Unlock()
		if len(out) > 0 || timeout <= 0 {
			return out
		}
		select {
		case <-wake:
		case <-deadline:
			return out
		case <-r.Context().Done():
			return out
		}
	}
}

// fail writes a Bot API error reply.
func fail(w http.ResponseWriter, status int, description string) {
	reply(w, status, map[string]any{"ok": false, "error_code": status, "description": description})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
