// Package agentchat is the contract of the MCP tools with which a connected app talks to a
// product's own in-app agent, so that an app that knows one product's tools knows them all:
//
//	send_agent_message  send the agent a message, in a new chat or one named by chatId; its reply
//	get_agent_chat      a chat's latest messages, oldest first
//	list_agent_chats    the person's chats with the agent, the latest activity first
//	update_agent_chat   rename, pin or archive a chat
//
// The arguments and answers are in contract.go. Each product writes the tools itself, with its own
// chat storage, agent, permission, limits, credits and descriptions, uses the names below, and
// calls Check in a test with its own tool list.
//
// Check reads schemas only. Every product also keeps these rules, and tests them itself:
//
//   - Leaving out chatId starts a new chat. One that is unknown, or another person's, answers
//     CodeNotFound.
//   - A call waits about 100 seconds at most, since apps give up soon after. A reply cut off there
//     is saved first, then returned with finished false; another message continues it.
//   - The app's message and the reply are saved in the chat before the answer goes out, and the
//     message is marked with the app's name.
//   - An app can never approve anything. What the agent wants to change waits for the person, in the
//     product, and the answer lists it: as proposals (cards in the chat, approved at the chat's
//     url), as changes (held by package approval, each with its own link), or both.
//   - update_agent_chat takes at least one of title, pinned and archived. It never deletes a chat or
//     changes its messages.
//   - A turn uses the person's AI allowance exactly as it does in the product.
package agentchat

// The tools' names. A product uses these constants, never its own strings.
const (
	ToolSend   = "send_agent_message"
	ToolGet    = "get_agent_chat"
	ToolList   = "list_agent_chats"
	ToolUpdate = "update_agent_chat"
)

// The error codes the tools share. Refusals about credits or permission keep the product's own.
const (
	CodeNotFound    = "not_found"    // no such chat of this person's
	CodeChatBusy    = "chat_busy"    // that chat already has a turn running
	CodeRateLimited = "rate_limited" // too many messages; try again later
	CodeAgentFailed = "agent_failed" // the model failed and no reply was saved
	CodeUnavailable = "unavailable"  // the agent can't be used here now
)
