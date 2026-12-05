package registry

// Seed is the starting registry. Realistic entries, because an empty list
// teaches nobody what the fields are for.
//
// None of them is scoped to a business, and that is a rule rather than an
// accident. Four of these used to name `vela` and `boxwood`, so a fresh install
// for anybody else got four rows that were invisible to every business they would
// ever create: granted, and then blocked with "scoped to vela". An example belongs
// to every business or it is not an example. TestTheSeedIsScopedToNobody says so.
// See docs/00-STANDARDS.md section 5.
func Seed() []Capability {
	return []Capability{
		{ID: "gmail", Kind: KindConnection, Name: "Gmail", Enabled: true,
			Summary: "Read, search, label and draft email.", Approval: ApprovalRequired,
			Credential: "pass: knockbot/<project>/gmail-oauth", Projects: []string{}},
		{ID: "google-drive", Kind: KindConnection, Name: "Google Drive", Enabled: true,
			Summary: "Read and write files in Drive.", Approval: ApprovalRequired,
			Credential: "pass: knockbot/<project>/google-oauth", Projects: []string{}},
		{ID: "clickup", Kind: KindConnection, Name: "ClickUp", Enabled: true,
			Summary: "Tasks and lists.", Approval: ApprovalRequired,
			Credential: "pass: knockbot/clickup-token", Projects: []string{}},
		{ID: "wordpress", Kind: KindConnection, Name: "WordPress", Enabled: true,
			Summary: "Read and publish posts and pages.", Approval: ApprovalRequired,
			Credential: "pass: knockbot/<project>/wp-app-password", Projects: []string{}},
		{ID: "ga4", Kind: KindConnection, Name: "Google Analytics 4", Enabled: true,
			Summary: "Read traffic and conversion data. Read-only by nature.", Approval: ApprovalNone,
			Credential: "pass: knockbot/<project>/ga4-service-account", Projects: []string{}},
		{ID: "telegram", Kind: KindConnection, Name: "Telegram", Enabled: true,
			Summary: "The live channel to Dale.", Approval: ApprovalNone,
			Credential: "pass: knockbot/telegram-bot-token", Projects: []string{}},
		{ID: "bank-export", Kind: KindConnection, Name: "Bank export folder", Enabled: true,
			Summary: "Read-only folder of downloaded statements.", Approval: ApprovalNone,
			Credential: "local path, no credential", Projects: []string{}},

		{ID: "draft-email", Kind: KindSkill, Name: "Draft an email", Enabled: true,
			Summary: "Write a reply in Dale's voice. Never sends.", Approval: ApprovalNone,
			Projects: []string{}},
		{ID: "send-email", Kind: KindSkill, Name: "Send an email", Enabled: true,
			Summary: "Actually sends a drafted email.", Approval: ApprovalRequired,
			Projects: []string{}},
		{ID: "reconcile-invoices", Kind: KindSkill, Name: "Reconcile invoices", Enabled: true,
			Summary: "Match invoices against the bank export and flag what doesn't.", Approval: ApprovalNone,
			Projects: []string{}},
		{ID: "weekly-traffic-summary", Kind: KindSkill, Name: "Weekly traffic summary", Enabled: true,
			Summary: "Summarise the week's numbers with links to the source.", Approval: ApprovalNone,
			Projects: []string{}},
		{ID: "publish-post", Kind: KindSkill, Name: "Publish a post", Enabled: true,
			Summary: "Puts an article live on the site.", Approval: ApprovalRequired,
			Projects: []string{}},
		{ID: "solve-captcha", Kind: KindSkill, Name: "Sign-in challenges", Enabled: true,
			Summary: "Passwords, 2FA codes and CAPTCHAs.", Approval: ApprovalNever,
			Projects: []string{}},
	}
}
