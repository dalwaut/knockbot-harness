// Package telegram is the knock: how KnockBot reaches a person.
//
// Long polling, not webhooks. That means no inbound door has to be open for
// KnockBot to reach you - it works with the tunnel shut, from a machine behind
// any router, and it is the reason Telegram rather than the MCP endpoint is the
// live channel.
package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const api = "https://api.telegram.org/bot"

type Bot struct {
	Token  string
	ChatID int64
	// Thread is the forum topic to post into. Zero means the group's General
	// topic, or an ordinary chat.
	Thread int64
	// Client is exposed so a test can answer without a network.
	Client *http.Client
	// base is the API root. A field rather than the constant so a test can
	// point the whole package at an httptest server and get real Telegram
	// bytes back.
	base string
	// OnMigrate is told when Telegram moves this chat to a new id, so whoever
	// stored that id can write the new one down. Without somewhere to record
	// it, every future process starts again on the dead id.
	OnMigrate func(to int64)
}

// To returns a copy that posts to a different chat - used to answer a direct
// message while the bot's home is a group.
func (b *Bot) To(chat int64) *Bot {
	c := *b
	c.ChatID = chat
	c.Thread = 0
	return &c
}

// In returns a copy of the bot that posts into one topic. A copy rather than a
// setting, so two agents writing at once cannot land in each other's thread.
func (b *Bot) In(thread int64) *Bot {
	c := *b
	c.Thread = thread
	return &c
}

func New(token string, chatID int64) *Bot {
	return &Bot{Token: token, ChatID: chatID, base: api,
		Client: &http.Client{Timeout: 70 * time.Second}}
}

func (b *Bot) call(method string, body any, out any) error {
	return b.callOnce(method, body, out, false)
}

// callOnce is call, plus whether this is already the retry after a migration -
// so following a move cannot become a loop between two ids.
func (b *Bot) callOnce(method string, body any, out any, retried bool) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	root := b.base
	if root == "" {
		root = api
	}
	resp, err := b.Client.Post(root+b.Token+"/"+method, "application/json", bytes.NewReader(buf))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)

	var envelope struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
		Parameters  struct {
			MigrateTo int64 `json:"migrate_to_chat_id"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("%s: unreadable reply: %s", method, truncate(string(raw), 200))
	}
	// Giving a basic group Topics turns it into a supergroup, and Telegram gives
	// the supergroup a new id and retires the old one. It says so in the failure
	// - the new id is right there in parameters - but only on a call that acts.
	// getChat keeps answering from the retired record, reporting a basic group
	// with no admins, so a setup screen built on getChat alone tells somebody to
	// go and do the things they have already done, for ever. This follows the
	// move once, tells whoever stored the id, and repeats the call.
	if !envelope.OK && envelope.Parameters.MigrateTo != 0 && !retried {
		to := envelope.Parameters.MigrateTo
		b.ChatID = to
		if b.OnMigrate != nil {
			b.OnMigrate(to)
		}
		if m, ok := body.(map[string]any); ok {
			if _, addressed := m["chat_id"]; addressed {
				m["chat_id"] = to
			}
		}
		return b.callOnce(method, body, out, true)
	}
	if !envelope.OK {
		return fmt.Errorf("%s: %s", method, envelope.Description)
	}
	if out != nil {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

// Me confirms the token works and says which bot it is.
func (b *Bot) Me() (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := b.call("getMe", map[string]any{}, &me); err != nil {
		return "", err
	}
	return me.Username, nil
}

// MeID is the bot own user id as well as its name. getChatMember needs the id
// to ask what rights the bot itself holds, and Me() only ever returned a name.
func (b *Bot) MeID() (int64, string, error) {
	var me struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if err := b.call("getMe", map[string]any{}, &me); err != nil {
		return 0, "", err
	}
	return me.ID, me.Username, nil
}

// Chat is what the group says about itself. IsForum is the only honest way to
// know Topics are on: no message carries it until somebody posts inside a
// topic, and the API cannot turn them on - only a person in the group can.
//
// Kind matters as much as IsForum. Telegram has two kinds of group and only one
// of them can ever have Topics: a "group" is the plain kind you get by picking a
// few people, and it has no Topics setting at all, so telling somebody to go and
// switch them on is telling them to find a control that is not there. A
// "supergroup" is the kind that can. Without this the two are indistinguishable
// here, because a basic group simply omits is_forum.
type Chat struct {
	ID      int64
	Title   string
	Kind    string // "group", "supergroup", "private", …
	IsForum bool
}

// Supergroup is whether Topics are even possible in this chat.
func (c Chat) Supergroup() bool { return c.Kind == "supergroup" }

func (b *Bot) Chat() (Chat, error) {
	var out struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Kind    string `json:"type"`
		IsForum bool   `json:"is_forum"`
	}
	if err := b.call("getChat", map[string]any{"chat_id": b.ChatID}, &out); err != nil {
		return Chat{}, err
	}
	return Chat{ID: out.ID, Title: out.Title, Kind: out.Kind, IsForum: out.IsForum}, nil
}

// Members is the size of the group. Nothing here needs the number: it is the
// cheapest call that *acts on* the chat rather than describing it, and so the
// cheapest way to find out whether the id is still the live one. getChat will
// happily describe a group that has been retired.
func (b *Bot) Members() (int, error) {
	var n int
	if err := b.call("getChatMemberCount", map[string]any{"chat_id": b.ChatID}, &n); err != nil {
		return 0, err
	}
	return n, nil
}

// Rights is what the bot may do in the chat. Without Admin it cannot see
// ordinary messages; without ManageTopics it cannot give an agent a thread.
// Both fail the same way from outside - nothing happens - which is why setup
// checks them rather than hoping.
type Rights struct {
	Status       string
	Admin        bool
	ManageTopics bool
}

func (b *Bot) Rights(botID int64) (Rights, error) {
	var out struct {
		Status          string `json:"status"`
		CanManageTopics bool   `json:"can_manage_topics"`
	}
	if err := b.call("getChatMember", map[string]any{
		"chat_id": b.ChatID, "user_id": botID,
	}, &out); err != nil {
		return Rights{}, err
	}
	return Rights{
		Status:       out.Status,
		Admin:        out.Status == "administrator" || out.Status == "creator",
		ManageTopics: out.CanManageTopics,
	}, nil
}

// InviteLink is the whole of "put the bot in the group": one tap opens
// Telegram own group picker, and the admin rights asked for here arrive
// already ticked on the confirmation. A bot cannot create a group - this is
// the closest thing there is, and it is the difference between a setup that
// gets finished and one that gets abandoned.
func InviteLink(username string) string {
	return "https://t.me/" + username +
		"?startgroup=true&admin=manage_topics+delete_messages+pin_messages+invite_users"
}

// Button is one tap-to-answer option.
type Button struct {
	Label string
	Data  string
}

// Send delivers a knock, optionally with one row of buttons.
func (b *Bot) Send(text string, buttons []Button) error {
	if len(buttons) == 0 {
		return b.SendRows(text, nil)
	}
	return b.SendRows(text, [][]Button{buttons})
}

// Typing shows "typing..." in the chat, or in the topic the bot is pointed at.
// Telegram clears it after about five seconds or when the next message lands,
// so anything that thinks for longer has to keep saying it.
func (b *Bot) Typing() error {
	msg := map[string]any{"chat_id": b.ChatID, "action": "typing"}
	if b.Thread != 0 {
		msg["message_thread_id"] = b.Thread
	}
	return b.call("sendChatAction", msg, nil)
}

// SendRows is Send with a full keyboard: several rows of buttons.
func (b *Bot) SendRows(text string, rows [][]Button) error {
	msg := map[string]any{
		"chat_id":    b.ChatID,
		"text":       trimForSend(text),
		"parse_mode": "HTML",
	}
	if b.Thread != 0 {
		msg["message_thread_id"] = b.Thread
	}
	if len(rows) > 0 {
		var keyboard [][]map[string]string
		for _, r := range rows {
			var row []map[string]string
			for _, btn := range r {
				row = append(row, map[string]string{
					"text": btn.Label, "callback_data": truncate(btn.Data, 60),
				})
			}
			if len(row) > 0 {
				keyboard = append(keyboard, row)
			}
		}
		if len(keyboard) > 0 {
			msg["reply_markup"] = map[string]any{"inline_keyboard": keyboard}
		}
	}
	return b.call("sendMessage", msg, nil)
}

// Update is one thing a person did: typed a reply, or tapped a button.
type Update struct {
	ID     int64
	ChatID int64
	Text   string
	// Tapped is the button's data, empty when they typed instead.
	Tapped string
	// CallbackID has to be answered or the button spins forever.
	CallbackID string
	// ReplyTo is the text of the message they replied to, which is how a
	// typed answer is matched to the job that asked.
	ReplyTo string
	// Thread is the forum topic it came from, so the answer goes back to the
	// same place rather than shouting into General.
	Thread int64
	// IsForum says the chat has topics turned on.
	IsForum bool
	// Joined is the bot itself being added to a group or promoted in one,
	// rather than anything a person said. It is how setup knows the bot has
	// landed without asking the person to type a code.
	Joined bool
	// Title is the group name, carried on a Joined update so setup can name
	// the group it is about to claim.
	Title string
	// Status is what the bot now is in that chat: member or administrator.
	Status string
}

type rawUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text     string `json:"text"`
		ThreadID int64  `json:"message_thread_id"`
		Chat     struct {
			ID      int64 `json:"id"`
			IsForum bool  `json:"is_forum"`
		} `json:"chat"`
		ReplyTo *struct {
			Text string `json:"text"`
		} `json:"reply_to_message"`
	} `json:"message"`
	CallbackQuery *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From struct {
			ID int64 `json:"id"`
		} `json:"from"`
		Message *struct {
			Text     string `json:"text"`
			ThreadID int64  `json:"message_thread_id"`
			Chat     struct {
				ID int64 `json:"id"`
			} `json:"chat"`
		} `json:"message"`
	} `json:"callback_query"`
	MyChatMember *struct {
		Chat struct {
			ID      int64  `json:"id"`
			Title   string `json:"title"`
			Type    string `json:"type"`
			IsForum bool   `json:"is_forum"`
		} `json:"chat"`
		NewChatMember struct {
			Status          string `json:"status"`
			CanManageTopics bool   `json:"can_manage_topics"`
		} `json:"new_chat_member"`
	} `json:"my_chat_member"`
}

// Poll waits for the next batch. offset is the last seen update id plus one.
func (b *Bot) Poll(offset int64, timeoutSec int) ([]Update, error) {
	var raw []rawUpdate
	err := b.call("getUpdates", map[string]any{
		"offset": offset, "timeout": timeoutSec,
		"allowed_updates": []string{"message", "callback_query", "my_chat_member"},
	}, &raw)
	if err != nil {
		return nil, err
	}
	var out []Update
	for _, r := range raw {
		u := Update{ID: r.UpdateID}
		switch {
		case r.MyChatMember != nil:
			m := r.MyChatMember
			// Opening the bot in a private chat produces one of these too.
			// Acting on it would pair the business to a person.
			if m.Chat.Type != "group" && m.Chat.Type != "supergroup" {
				continue
			}
			// Being removed arrives the same way as being added.
			if m.NewChatMember.Status == "left" || m.NewChatMember.Status == "kicked" {
				continue
			}
			u.Joined = true
			u.ChatID = m.Chat.ID
			u.Title = m.Chat.Title
			u.IsForum = m.Chat.IsForum
			u.Status = m.NewChatMember.Status
		case r.CallbackQuery != nil:
			u.Tapped = r.CallbackQuery.Data
			u.CallbackID = r.CallbackQuery.ID
			u.ChatID = r.CallbackQuery.From.ID
			if r.CallbackQuery.Message != nil {
				u.ReplyTo = r.CallbackQuery.Message.Text
				u.ChatID = r.CallbackQuery.Message.Chat.ID
				u.Thread = r.CallbackQuery.Message.ThreadID
			}
		case r.Message != nil:
			u.Text = strings.TrimSpace(r.Message.Text)
			u.ChatID = r.Message.Chat.ID
			u.Thread = r.Message.ThreadID
			u.IsForum = r.Message.Chat.IsForum
			if r.Message.ReplyTo != nil {
				u.ReplyTo = r.Message.ReplyTo.Text
			}
		default:
			continue
		}
		out = append(out, u)
	}
	return out, nil
}

// Admins lists the user ids that administer the paired chat. Used to decide
// whose direct messages to trust: a bot in a group can be messaged by anyone
// who finds it, and the people who run the group are the ones who may drive it.
func (b *Bot) Admins() ([]int64, error) {
	var out []struct {
		User struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	if err := b.call("getChatAdministrators", map[string]any{"chat_id": b.ChatID}, &out); err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out))
	for _, m := range out {
		ids = append(ids, m.User.ID)
	}
	return ids, nil
}

// CreateTopic makes a forum topic and returns its thread id. This is why one
// bot with topics beats one bot per agent: a new agent gets its own thread by
// API call, with nobody visiting BotFather.
func (b *Bot) CreateTopic(name string, iconColor int) (int64, error) {
	var out struct {
		ThreadID int64 `json:"message_thread_id"`
	}
	req := map[string]any{"chat_id": b.ChatID, "name": truncate(name, 120)}
	if iconColor != 0 {
		req["icon_color"] = iconColor
	}
	if err := b.call("createForumTopic", req, &out); err != nil {
		return 0, err
	}
	return out.ThreadID, nil
}

// RenameTopic changes a topic's name in place.
//
// An agent's topic is created with its name, and the name was the one thing that
// could change afterwards - so a renamed agent kept talking in a thread titled
// with whatever it used to be called.
func (b *Bot) RenameTopic(thread int64, name string) error {
	return b.call("editForumTopic", map[string]any{
		"chat_id": b.ChatID, "message_thread_id": thread,
		"name": truncate(name, 120),
	}, nil)
}

// CloseTopic shuts a topic without deleting what was said in it.
//
// Used when an agent leaves a business: the thread should stop accepting messages,
// but a conversation is a record and deleting it loses the history along with the
// thread. Telegram also has deleteForumTopic, which does destroy it; closing is the
// one that keeps the past.
func (b *Bot) CloseTopic(thread int64) error {
	return b.call("closeForumTopic", map[string]any{
		"chat_id": b.ChatID, "message_thread_id": thread,
	}, nil)
}

// TopicColours are the six Telegram allows, so agents are visually distinct.
var TopicColours = []int{0x6FB9F0, 0xFFD67E, 0xCB86DB, 0x8EEE98, 0xFF93B2, 0xFB6F5F}

// AnswerCallback stops the button spinning. Skipping this is why a tapped
// button looks like it did nothing.
func (b *Bot) AnswerCallback(id, note string) error {
	return b.call("answerCallbackQuery", map[string]any{
		"callback_query_id": id, "text": note,
	}, nil)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	// Never mid-rune: a dangling byte becomes U+FFFD on the wire, and in
	// callback data it becomes a button whose id no longer matches anything.
	for n > 0 && !utf8.ValidString(s[:n]) {
		n--
	}
	return s[:n] + "…"
}

// SendLimit is the most a message may be once it is formatted. Telegram's own
// limit is 4096; the rest is room for the keyboard and for the fact that
// Telegram does not count bytes the way len() does.
//
// Knock.Format is the authority on a knock's length and cuts the body before
// escaping it, which is the only place that can cut without breaking the
// markup. trimForSend is the backstop for everything else this bot sends.
const SendLimit = 3900

// trimForSend is the last thing between a message and Telegram. A blind byte
// slice can land inside an &amp; or inside a <code> tag, and Telegram answers
// malformed HTML with a 400 - so the message never arrives at all, which is
// worse than arriving short. This backs off past a half-written entity or tag
// as well as past a half-written rune.
func trimForSend(s string) string {
	if len(s) <= SendLimit {
		return s
	}
	cut := truncate(s, SendLimit-len("…"))
	if i := strings.LastIndexAny(cut, "&<"); i >= 0 && !strings.ContainsAny(cut[i:], ";>") {
		cut = cut[:i] + "…"
	}
	return cut
}

// Escape makes text safe for HTML parse mode. Agent output is full of angle
// brackets and ampersands; unescaped, Telegram rejects the whole message and
// the knock silently never arrives.
func Escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// RichText turns what an agent wrote into what Telegram can show.
//
// Agents write markdown, because that is how anything that writes prose writes
// emphasis. Telegram's HTML mode has no idea what an asterisk means, so it
// arrived literally: "**done**" with the stars still on it, in every knock. The
// viewer had the same fault for the same reason, and the agent asked to fix it
// could not - display is not something an agent can reach, and it should not be.
//
// Telegram supports b, i, u, s, code, pre, a and blockquote, and nothing else.
// So headings become bold lines and a table stays as it was typed: dropping to
// plain text is honest, where sending a heading Telegram cannot parse loses the
// whole message.
//
// Escaping happens here, first and once, so a converted tag is never escaped and
// text that merely looks like a tag never becomes one.
func RichText(s string) string {
	out := Escape(s)

	// Fenced code first: nothing inside it is markup.
	var blocks []string
	out = fence.ReplaceAllStringFunc(out, func(m string) string {
		inner := fence.FindStringSubmatch(m)[2]
		blocks = append(blocks, "<pre>"+strings.TrimRight(inner, "\n")+"</pre>")
		return "\x00B" + strconv.Itoa(len(blocks)-1) + "\x00"
	})

	lines := strings.Split(out, "\n")
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(trimmed)]
		switch {
		case strings.HasPrefix(trimmed, "#"):
			// A heading is a bold line. Telegram has no headings, and the hashes
			// on their own read as noise.
			lines[i] = indent + "<b>" + strings.TrimSpace(strings.TrimLeft(trimmed, "#")) + "</b>"
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			lines[i] = indent + "• " + trimmed[2:]
		case strings.HasPrefix(trimmed, "&gt; "):
			lines[i] = indent + "<blockquote>" + trimmed[5:] + "</blockquote>"
		}
	}
	out = strings.Join(lines, "\n")

	// A vault wikilink is a real link. Agents reading the vault quote note titles
	// the way the vault writes them, [[like this]], and raw brackets in a chat
	// bubble are no use to anybody. The viewer resolves a note by name, which is
	// exactly what a wikilink means, so the title becomes the thing you can open.
	// With no viewer configured the brackets come off and the title stays.
	out = wikiLink.ReplaceAllStringFunc(out, func(m string) string {
		name := wikiLink.FindStringSubmatch(m)[1]
		shown := name
		if i := strings.Index(name, "|"); i >= 0 { // [[Note|what to call it]]
			shown, name = name[i+1:], name[:i]
		}
		base := strings.TrimRight(os.Getenv("KNOCKBOT_VAULT_VIEWER"), "/")
		if base == "" {
			return shown
		}
		return `<a href="` + base + "/wiki/vault/" + url.PathEscape(name) + `">` + shown + "</a>"
	})

	out = inlineCode.ReplaceAllString(out, "<code>$1</code>")
	out = bold.ReplaceAllString(out, "<b>$1</b>")
	out = italic.ReplaceAllString(out, "${1}<i>$2</i>")
	out = mdLink.ReplaceAllString(out, `<a href="$2">$1</a>`)

	for i, b := range blocks {
		out = strings.ReplaceAll(out, "\x00B"+strconv.Itoa(i)+"\x00", b)
	}
	return out
}

var (
	fence      = regexp.MustCompile("(?s)```(\\w*)\\n(.*?)```")
	inlineCode = regexp.MustCompile("`([^`\n]+)`")
	bold       = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	italic     = regexp.MustCompile(`(^|[^*\w])\*([^*\n]+)\*`)
	mdLink     = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^)\s]+)\)`)
	wikiLink   = regexp.MustCompile(`\[\[([^\]\n]+)\]\]`)
)

// SendFile delivers a file into the chat. Better than a link for anything
// small: nothing has to be exposed, nothing needs signing in, and it works
// with the public door shut.
func (b *Bot) SendFile(path, caption string) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	info, err := fh.Stat()
	if err != nil {
		return err
	}
	// Telegram's limit for a bot upload is 50 MB. Anything near that is not a
	// file you want to read on a phone anyway.
	if info.Size() > 45<<20 {
		return fmt.Errorf("%s is %d MB — too big to send", filepath.Base(path), info.Size()>>20)
	}

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("chat_id", strconv.FormatInt(b.ChatID, 10))
	if b.Thread != 0 {
		_ = w.WriteField("message_thread_id", strconv.FormatInt(b.Thread, 10))
	}
	if caption != "" {
		_ = w.WriteField("caption", truncate(caption, 1000))
		_ = w.WriteField("parse_mode", "HTML")
	}
	part, err := w.CreateFormFile("document", filepath.Base(path))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, fh); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	resp, err := b.Client.Post(api+b.Token+"/sendDocument", w.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var envelope struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(raw, &envelope)
	if !envelope.OK {
		return fmt.Errorf("sendDocument: %s", envelope.Description)
	}
	return nil
}

// Command is one entry in the bot's menu.
type Command struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// SetCommands publishes the menu, so the commands are discoverable from the
// paperclip rather than remembered.
func (b *Bot) SetCommands(cmds []Command) error {
	return b.call("setMyCommands", map[string]any{"commands": cmds}, nil)
}
