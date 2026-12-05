package telegram

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeTelegram answers with real Telegram bytes rather than with structs of our
// own, because a fake built from our types can never disagree with them - the
// trap that hid the Bridge id bug for a week.
func fakeTelegram(t *testing.T, replies map[string]string) (*Bot, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, method+" "+string(body))
		reply, ok := replies[method]
		if !ok {
			w.Write([]byte(`{"ok":false,"description":"unexpected ` + method + `"}`))
			return
		}
		w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	b := New("TOKEN", -100123)
	b.Client = srv.Client()
	b.base = srv.URL + "/bot"
	return b, &asked
}

// The bot being added to a group arrives as my_chat_member, which Poll did not
// ask for - so the deep-link setup had no way to know the bot had landed.
func TestPollSeesTheBotBeingAddedToAGroup(t *testing.T) {
	b, asked := fakeTelegram(t, map[string]string{"getUpdates": `{"ok":true,"result":[
      {"update_id":7,"my_chat_member":{
        "chat":{"id":-1001234567890,"title":"Edge","type":"supergroup","is_forum":true},
        "from":{"id":5,"is_bot":false},
        "date":1758654000,
        "old_chat_member":{"user":{"id":9,"is_bot":true},"status":"left"},
        "new_chat_member":{"user":{"id":9,"is_bot":true},"status":"administrator","can_manage_topics":true}}}]}`})

	ups, err := b.Poll(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 1 {
		t.Fatalf("want one update, got %d", len(ups))
	}
	u := ups[0]
	if !u.Joined {
		t.Error("the bot joining a group did not come through as Joined")
	}
	if u.ChatID != -1001234567890 || u.Title != "Edge" || !u.IsForum {
		t.Errorf("group details lost: %+v", u)
	}
	if u.Status != "administrator" {
		t.Errorf("status lost: %q", u.Status)
	}
	if !strings.Contains((*asked)[0], "my_chat_member") {
		t.Errorf("Poll never asked Telegram for my_chat_member: %s", (*asked)[0])
	}
}

// Every private chat produces a my_chat_member too, the first time anyone opens
// the bot. Treating one as "the group has been found" would pair the business
// to a person.
func TestAPrivateChatIsNotAGroupLanding(t *testing.T) {
	b, _ := fakeTelegram(t, map[string]string{"getUpdates": `{"ok":true,"result":[
      {"update_id":8,"my_chat_member":{
        "chat":{"id":5551212,"type":"private","first_name":"Dale"},
        "from":{"id":5551212,"is_bot":false},
        "date":1758654000,
        "old_chat_member":{"user":{"id":9,"is_bot":true},"status":"left"},
        "new_chat_member":{"user":{"id":9,"is_bot":true},"status":"member"}}}]}`})

	ups, err := b.Poll(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 0 {
		t.Fatalf("a private chat should not look like a group landing: %+v", ups)
	}
}

// Being removed arrives the same way as being added. Pairing on it would point
// the business at a group it was just thrown out of.
func TestLeavingIsNotJoining(t *testing.T) {
	b, _ := fakeTelegram(t, map[string]string{"getUpdates": `{"ok":true,"result":[
      {"update_id":9,"my_chat_member":{
        "chat":{"id":-1001234567890,"title":"Edge","type":"supergroup"},
        "from":{"id":5,"is_bot":false},
        "date":1758654000,
        "old_chat_member":{"user":{"id":9,"is_bot":true},"status":"administrator"},
        "new_chat_member":{"user":{"id":9,"is_bot":true},"status":"left"}}}]}`})

	ups, err := b.Poll(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 0 {
		t.Fatalf("being removed should produce nothing to act on: %+v", ups)
	}
}

// Topics cannot be turned on through the API, so the only honest way to know is
// to ask the chat. Pairing into a group with Topics off gives every agent one
// shared thread, silently.
func TestChatSaysWhetherTopicsAreOn(t *testing.T) {
	b, _ := fakeTelegram(t, map[string]string{"getChat": `{"ok":true,"result":
      {"id":-1001234567890,"title":"Edge","type":"supergroup","is_forum":true,
       "permissions":{"can_send_messages":true},"max_reaction_count":11,"accent_color_id":0}}`})

	c, err := b.Chat()
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsForum || c.Title != "Edge" {
		t.Errorf("want the forum flag and the title, got %+v", c)
	}
}

func TestChatWithTopicsOffSaysSo(t *testing.T) {
	b, _ := fakeTelegram(t, map[string]string{"getChat": `{"ok":true,"result":
      {"id":-1001234567890,"title":"Edge","type":"supergroup"}}`})

	c, err := b.Chat()
	if err != nil {
		t.Fatal(err)
	}
	if c.IsForum {
		t.Error("a chat with no is_forum field is not a forum")
	}
}

// An ordinary member cannot read the group and cannot make a topic, and both
// failures look the same from outside: nothing happens.
func TestRightsDistinguishesAdminFromMember(t *testing.T) {
	admin, _ := fakeTelegram(t, map[string]string{"getChatMember": `{"ok":true,"result":
      {"user":{"id":9,"is_bot":true,"username":"Edge_Bot"},"status":"administrator",
       "can_be_edited":false,"can_manage_chat":true,"can_delete_messages":true,
       "can_manage_topics":true,"can_pin_messages":true}}`})
	r, err := admin.Rights(9)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Admin || !r.ManageTopics {
		t.Errorf("an administrator with can_manage_topics reads as %+v", r)
	}

	plain, _ := fakeTelegram(t, map[string]string{"getChatMember": `{"ok":true,"result":
      {"user":{"id":9,"is_bot":true,"username":"Edge_Bot"},"status":"member"}}`})
	r, err = plain.Rights(9)
	if err != nil {
		t.Fatal(err)
	}
	if r.Admin || r.ManageTopics {
		t.Errorf("a plain member reads as %+v", r)
	}
}

// getChatMember needs the bot own id, which Me() never returned.
func TestMeIDCarriesTheBotsOwnID(t *testing.T) {
	b, _ := fakeTelegram(t, map[string]string{"getMe": `{"ok":true,"result":
      {"id":8123456789,"is_bot":true,"first_name":"Edge","username":"Edge_Bot",
       "can_join_groups":true,"can_read_all_group_messages":false,"supports_inline_queries":false}}`})
	id, who, err := b.MeID()
	if err != nil {
		t.Fatal(err)
	}
	if id != 8123456789 || who != "Edge_Bot" {
		t.Errorf("got %d / %q", id, who)
	}
}

// The link is the whole of step two: one tap, the group picker, and Telegram
// offering the admin rights already ticked.
func TestInviteLinkAsksForManageTopics(t *testing.T) {
	got := InviteLink("Edge_Bot")
	if !strings.HasPrefix(got, "https://t.me/Edge_Bot?startgroup=") {
		t.Fatalf("not a startgroup link: %s", got)
	}
	if !strings.Contains(got, "admin=") || !strings.Contains(got, "manage_topics") {
		t.Errorf("a link that does not ask for Manage Topics leaves the bot unable to make a topic: %s", got)
	}
}

var _ = json.Marshal

// Telegram has two kinds of group and only one of them can ever have Topics.
// A basic group does not report is_forum at all, so without reading the type the
// two are indistinguishable here - and setup then tells somebody to go and
// switch on a setting their group does not have. VelaTours sat at
// "step 3 of 3" for exactly this reason: a basic group, and an instruction that
// could not be followed.
func TestChatSaysWhichKindOfGroupItIs(t *testing.T) {
	basic, _ := fakeTelegram(t, map[string]string{"getChat": `{"ok":true,"result":
      {"id":-5550001111,"title":"VelaTours","type":"group"}}`})
	c, err := basic.Chat()
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != "group" {
		t.Errorf("kind = %q, want group", c.Kind)
	}
	if c.Supergroup() {
		t.Error("a basic group is not a supergroup, and cannot be given Topics")
	}
	if c.IsForum {
		t.Error("a basic group cannot be a forum")
	}

	super, _ := fakeTelegram(t, map[string]string{"getChat": `{"ok":true,"result":
      {"id":-1001234567890,"title":"Edge","type":"supergroup","is_forum":true}}`})
	c, err = super.Chat()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Supergroup() || !c.IsForum {
		t.Errorf("want a forum supergroup, got %+v", c)
	}
}

// stagedTelegram answers from a function rather than a fixed table, so a test can
// reply differently the second time - which is the only way to watch a retry.
func stagedTelegram(t *testing.T, reply func(method, body string) string) (*Bot, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, method+" "+string(body))
		w.Write([]byte(reply(method, string(body))))
	}))
	t.Cleanup(srv.Close)
	b := New("TOKEN", -100123)
	b.Client = srv.Client()
	b.base = srv.URL + "/bot"
	return b, &asked
}

// Giving a basic group Topics turns it into a supergroup with a new id, and
// retires the old one. Telegram says so only on a call that acts on the chat, and
// it puts the new id in the failure. Not reading that is how VelaTours
// came to sit on "step 3 of 3" while its group was already set up correctly:
// every knock went to a retired id, and getChat kept describing the retired
// record as a basic group with no admins, so setup asked for work already done.
func TestAMigratedGroupIsFollowedOnce(t *testing.T) {
	const old, moved = int64(-5550001111), int64(-1009876543210)
	b, asked := stagedTelegram(t, func(method, body string) string {
		if strings.Contains(body, "-5550001111") {
			return `{"ok":false,"error_code":400,
			  "description":"Bad Request: group chat was upgraded to a supergroup chat",
			  "parameters":{"migrate_to_chat_id":-1009876543210}}`
		}
		return `{"ok":true,"result":7}`
	})
	b.ChatID = old
	var told int64
	b.OnMigrate = func(to int64) { told = to }

	n, err := b.Members()
	if err != nil {
		t.Fatalf("the call should have landed on the new id: %v", err)
	}
	if n != 7 {
		t.Errorf("members = %d, want 7", n)
	}
	if told != moved {
		t.Errorf("OnMigrate was told %d — so whoever stored the id never learns the new one", told)
	}
	if b.ChatID != moved {
		t.Errorf("ChatID = %d, want %d", b.ChatID, moved)
	}
	if len(*asked) != 2 {
		t.Fatalf("wanted the call and one retry, got %d: %v", len(*asked), *asked)
	}
	if !strings.Contains((*asked)[1], "-1009876543210") {
		t.Errorf("the retry did not use the new id: %s", (*asked)[1])
	}
}

// A chat that keeps reporting a move must surface as an error rather than
// bouncing between two ids for ever.
func TestAnEndlessMigrationStops(t *testing.T) {
	b, asked := stagedTelegram(t, func(method, body string) string {
		return `{"ok":false,"error_code":400,"description":"Bad Request: upgraded",
		  "parameters":{"migrate_to_chat_id":-1009999999999}}`
	})
	b.ChatID = -5550001111
	if _, err := b.Members(); err == nil {
		t.Error("want an error once following the move has been tried")
	}
	if len(*asked) > 2 {
		t.Errorf("followed the move %d times; once is the limit", len(*asked))
	}
}

// A reply takes half a minute of thinking, and a topic that stays silent for
// that long reads as a bot that did not hear. Typing must land in the agent's
// own topic, or it shows in General while the answer appears somewhere else.
func TestTypingShowsInTheAgentsTopic(t *testing.T) {
	b, asked := fakeTelegram(t, map[string]string{"sendChatAction": `{"ok":true,"result":true}`})
	if err := b.In(42).Typing(); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 1 {
		t.Fatalf("want one call, got %v", *asked)
	}
	got := (*asked)[0]
	for _, want := range []string{"sendChatAction ", `"action":"typing"`, `"chat_id":-100123`, `"message_thread_id":42`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}
