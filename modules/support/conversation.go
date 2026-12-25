package support

import (
	"time"

	"app/models"
)

const (
	StatusOpen   = "open"
	StatusClosed = "closed"

	FromVisitor = "visitor"
	FromAgent   = "agent"
	// FromNote is an agent's internal note, which the visitor never sees.
	FromNote = "note"
	// FromSystem is a line about the chat itself (who joined, that it
	// ended), its Body an i18n.Text rendered in each reader's language.
	FromSystem = "system"
	// FromBot is a canned line Settings write for the agents: the welcome
	// and an agent's greeting. It neither answers the visitor nor counts as
	// a reply.
	FromBot = "bot"
)

// Conversation is one visitor's chat. AgentID is empty while it waits for
// an agent: none was online when it started. A chat a tenant's user started
// from their console names the tenant, and RequesterID is that user's id in
// the tenant's database.
type Conversation struct {
	ID              int64      `json:"id"`
	VisitorName     string     `json:"visitor_name"`
	VisitorEmail    string     `json:"visitor_email"`
	VisitorLanguage string     `json:"visitor_language"`
	AgentID         *int64     `json:"agent_id"`
	TenantID        *int64     `json:"tenant_id"`
	RequesterID     *int64     `json:"requester_id"`
	Status          string     `json:"status"`
	LastMessageAt   *time.Time `json:"last_message_at"`
	// Tag is the category an agent filed the chat under, one of Settings'.
	Tag *string `json:"tag"`
	// Rating (1–5) and RatingComment are the visitor's verdict once it ended.
	Rating          *int       `json:"rating"`
	RatingComment   *string    `json:"rating_comment"`
	RatedAt         *time.Time `json:"rated_at"`
	FirstResponseAt *time.Time `json:"first_response_at"`
	// AwaitingSince is when the visitor's unanswered messages began; nil
	// once an agent replied.
	AwaitingSince *time.Time `json:"awaiting_since"`
	// AssignedAt is when the current agent got the chat.
	AssignedAt *time.Time `json:"assigned_at"`
	// VisitorReadAt and AgentReadAt are when each side last saw the chat
	// with the other's latest message in it.
	VisitorReadAt *time.Time `json:"visitor_read_at"`
	AgentReadAt   *time.Time `json:"agent_read_at"`
	ClosedAt      *time.Time `json:"closed_at"`
	// VisitorIP, VisitorAgent (the User-Agent) and VisitorPage (the page
	// they came from) are for agents only.
	VisitorIP    *string        `json:"visitor_ip"`
	VisitorAgent *string        `json:"visitor_agent"`
	VisitorPage  *string        `json:"visitor_page"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Agent        *models.User   `json:"agent,omitzero" model:"belongs_to,foreign_key=agent_id"`
	Tenant       *models.Tenant `json:"tenant,omitzero" model:"belongs_to"`
}

func (Conversation) TableName() string { return "support_conversations" }

// Message is written by the visitor, or by the agent in UserID.
type Message struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversation_id"`
	Sender         string `json:"sender"`
	UserID         *int64 `json:"user_id"`
	Body           string `json:"body"`
	// ReplyToID is the earlier message of the chat this one quotes.
	ReplyToID *int64 `json:"reply_to_id"`
	// RecalledAt is when its writer took it back, emptying it.
	RecalledAt *time.Time `json:"recalled_at"`
	// EditedAt is when its agent last changed its words.
	EditedAt *time.Time `json:"edited_at"`
	// AttachmentPath is an image on the private disk; Name is the sender's
	// file name and Type its MIME type, detected from its bytes.
	AttachmentPath *string   `json:"-"`
	AttachmentName *string   `json:"attachment_name"`
	AttachmentType *string   `json:"attachment_type"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Message) TableName() string { return "support_messages" }

// QuickReply is a canned answer the console's agents share.
type QuickReply struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (QuickReply) TableName() string { return "support_quick_replies" }

// Translation is a message's Body in Language, a BCP 47 tag.
type Translation struct {
	ID        int64     `json:"id"`
	MessageID int64     `json:"message_id"`
	Language  string    `json:"language"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Translation) TableName() string { return "support_translations" }

// MessageEdit is the words a message had until an edit at CreatedAt.
type MessageEdit struct {
	ID        int64     `json:"id"`
	MessageID int64     `json:"message_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MessageEdit) TableName() string { return "support_message_edits" }
