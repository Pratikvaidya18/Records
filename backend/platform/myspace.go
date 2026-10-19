package platform

// MySpace conversation transcript (HOME01). The guided assistant in the
// browser is rule-based: it answers from the same API calls the menus use.
// This file only stores what was said, so the chat is tracked and scoped:
// one transcript per user within their organisation, never shared with
// other users or other organisations. Cards hold references and summary
// numbers that the API already returned to that user.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	chatListLimit   = 100       // messages returned by GET /myspace/conversation
	chatKeep        = 200       // messages kept per user (oldest dropped first)
	chatMaxText     = 4000      // characters per message
	chatMaxCardSize = 16 * 1024 // bytes of card JSON per message
)

var chatSources = map[string]bool{"typed": true, "menu": true, "rail": true}

// ChatMessage is one turn of a user's MySpace conversation.
type ChatMessage struct {
	ID        string          `json:"id"`
	OrgID     string          `json:"-"`
	UserID    string          `json:"-"`
	Role      string          `json:"role"`   // user | assistant
	Source    string          `json:"source"` // typed | menu | rail (how a user turn was started)
	Text      string          `json:"text"`
	Card      json.RawMessage `json:"card,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

// chatRecord is the stored form (ChatMessage hides org and user in the API).
type chatRecord struct {
	ID        string          `json:"id"`
	OrgID     string          `json:"org_id"`
	UserID    string          `json:"user_id"`
	Role      string          `json:"role"`
	Source    string          `json:"source"`
	Text      string          `json:"text"`
	Card      json.RawMessage `json:"card,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

func (m ChatMessage) MarshalJSON() ([]byte, error) {
	type pub struct {
		ID        string          `json:"id"`
		Role      string          `json:"role"`
		Source    string          `json:"source,omitempty"`
		Text      string          `json:"text"`
		Card      json.RawMessage `json:"card,omitempty"`
		CreatedAt time.Time       `json:"created_at"`
	}
	return json.Marshal(pub{m.ID, m.Role, m.Source, m.Text, m.Card, m.CreatedAt})
}

func chatKey(orgID, userID string) string { return orgID + "|" + userID }

// ---------- handlers ----------

func (s *Server) handleGetConversation(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	msgs, err := s.repo.ListChat(a.Org.ID, a.User.ID)
	if err != nil {
		return repoErr(err)
	}
	if len(msgs) > chatListLimit {
		msgs = msgs[len(msgs)-chatListLimit:]
	}
	if msgs == nil {
		msgs = []ChatMessage{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "limit": chatListLimit})
	return nil
}

func (s *Server) handlePostMessage(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Role   string          `json:"role"`
		Source string          `json:"source"`
		Text   string          `json:"text"`
		Card   json.RawMessage `json:"card"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Role, in.Text = strings.TrimSpace(in.Role), strings.TrimSpace(in.Text)
	if in.Role != "user" && in.Role != "assistant" {
		return errf(http.StatusBadRequest, "bad_role", "role must be user or assistant")
	}
	in.Source = strings.TrimSpace(in.Source)
	switch {
	case in.Role == "assistant":
		in.Source = ""
	case in.Source == "":
		in.Source = "typed"
	case !chatSources[in.Source]:
		return errf(http.StatusBadRequest, "bad_source", "source must be typed, menu or rail")
	}
	if !utf8.ValidString(in.Text) || utf8.RuneCountInString(in.Text) > chatMaxText {
		return errf(http.StatusBadRequest, "too_long", "text must be valid UTF-8 and at most %d characters", chatMaxText)
	}
	card := bytes.TrimSpace(in.Card)
	if bytes.Equal(card, []byte("null")) {
		card = nil
	}
	if len(card) > 0 {
		if len(card) > chatMaxCardSize {
			return errf(http.StatusRequestEntityTooLarge, "card_too_large", "card must be at most %d bytes", chatMaxCardSize)
		}
		if card[0] != '{' {
			return errf(http.StatusBadRequest, "bad_card", "card must be a JSON object")
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, card); err != nil {
			return errf(http.StatusBadRequest, "bad_card", "card is not valid JSON")
		}
		card = buf.Bytes()
	}
	if in.Text == "" && len(card) == 0 {
		return errf(http.StatusBadRequest, "empty", "a message needs text or a card")
	}
	m := ChatMessage{ID: newID("msg_"), OrgID: a.Org.ID, UserID: a.User.ID, Role: in.Role, Source: in.Source, Text: in.Text, Card: json.RawMessage(card), CreatedAt: s.now()}
	if err := s.repo.AppendChat(m, chatKeep); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, m)
	return nil
}

func (s *Server) handleClearConversation(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if err := s.repo.ClearChat(a.Org.ID, a.User.ID); err != nil {
		return repoErr(err)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------- FileStore ----------

func (f *FileStore) ListChat(orgID, userID string) ([]ChatMessage, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	src := f.st.Chats[chatKey(orgID, userID)]
	out := make([]ChatMessage, 0, len(src))
	for _, m := range src {
		if m.OrgID == orgID && m.UserID == userID { // defence in depth
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *FileStore) AppendChat(m ChatMessage, keep int) error {
	key := chatKey(m.OrgID, m.UserID)
	return f.mutate(func(st *fileState) (func(), error) {
		u := restoreKey(st.Chats, key)
		list := append(append([]ChatMessage(nil), st.Chats[key]...), m)
		if keep > 0 && len(list) > keep {
			list = list[len(list)-keep:]
		}
		st.Chats[key] = list
		return u, nil
	})
}

func (f *FileStore) ClearChat(orgID, userID string) error {
	key := chatKey(orgID, userID)
	return f.mutate(func(st *fileState) (func(), error) {
		u := restoreKey(st.Chats, key)
		delete(st.Chats, key)
		return u, nil
	})
}

// Stored form keeps org and user ids (the API form hides them).
func (m *ChatMessage) UnmarshalJSON(b []byte) error {
	var r chatRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	*m = ChatMessage(r)
	return nil
}
