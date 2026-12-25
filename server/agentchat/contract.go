package agentchat

// field is one argument or answer field, as its JSON Schema must say it.
type field struct {
	name     string
	kind     string // a JSON Schema type; "number" also accepts "integer"
	nullable bool   // may also be null
	optional bool   // an argument an app may leave out; an answer field a product may not have
	// keywords the schema must hold with exactly these values
	limits map[string]float64
	// def is what a left-out argument means. A schema need not say it, but may not say another.
	def any
	// fields of an object, or of an array's items; nil when the product decides them
	fields []field
}

// tool is one tool's arguments and answer.
type tool struct {
	name         string
	args, answer []field
}

// contract is the four tools. maxMessage is the product's own longest message, in characters.
func contract(maxMessage int) []tool {
	id := map[string]float64{"minLength": 1, "maxLength": 64}
	proposal := []field{{name: "kind", kind: "string"}, {name: "summary", kind: "string"}}
	// As a held write's approval_required answer names them; get_change reads one.
	changes := field{name: "changes", kind: "array", optional: true, fields: []field{
		{name: "changeId", kind: "string"},
		{name: "approveUrl", kind: "string"},
		{name: "expiresAt", kind: "string"}, // ISO 8601
	}}
	proposals := field{name: "proposals", kind: "array", optional: true, fields: proposal}
	model := field{name: "model", kind: "object", optional: true} // the model in use, as the product says it
	chat := []field{
		{name: "chatId", kind: "string"},
		{name: "title", kind: "string", nullable: true},
		{name: "lastActivityAt", kind: "string"}, // ISO 8601
		{name: "messageCount", kind: "number"},
		{name: "pinned", kind: "boolean"},
		{name: "archived", kind: "boolean"},
		{name: "url", kind: "string"},
	}
	return []tool{
		{
			name: ToolSend,
			args: []field{
				{name: "chatId", kind: "string", optional: true, limits: id},
				{name: "message", kind: "string", limits: map[string]float64{"minLength": 1, "maxLength": float64(maxMessage)}},
			},
			answer: []field{
				{name: "chatId", kind: "string"},
				{name: "reply", kind: "string"}, // Markdown
				{name: "finished", kind: "boolean"},
				{name: "url", kind: "string"}, // the chat in the product
				proposals, changes, model,
			},
		},
		{
			name: ToolGet,
			args: []field{
				{name: "chatId", kind: "string", limits: id},
				{name: "limit", kind: "integer", optional: true, limits: map[string]float64{"minimum": 1, "maximum": 50}, def: 10.0},
			},
			answer: []field{
				{name: "chatId", kind: "string"},
				{name: "messages", kind: "array", fields: []field{ // oldest first
					{name: "role", kind: "string"}, // user or assistant
					{name: "content", kind: "string"},
					proposals, changes,
				}},
				{name: "url", kind: "string"},
				{name: "openProposals", kind: "array", optional: true, fields: proposal}, // every one still waiting in the chat
				changes, model,
			},
		},
		{
			name: ToolList,
			args: []field{
				{name: "archived", kind: "boolean", optional: true, def: false},
				{name: "limit", kind: "integer", optional: true, limits: map[string]float64{"minimum": 1, "maximum": 100}, def: 20.0},
				{name: "offset", kind: "integer", optional: true, limits: map[string]float64{"minimum": 0}, def: 0.0},
			},
			answer: []field{
				{name: "chats", kind: "array", fields: chat},
				{name: "total", kind: "number"},
			},
		},
		{
			name: ToolUpdate,
			args: []field{
				{name: "chatId", kind: "string", limits: id},
				{name: "title", kind: "string", optional: true, limits: map[string]float64{"minLength": 1, "maxLength": 120}},
				{name: "pinned", kind: "boolean", optional: true},
				{name: "archived", kind: "boolean", optional: true},
			},
			answer: chat,
		},
	}
}
