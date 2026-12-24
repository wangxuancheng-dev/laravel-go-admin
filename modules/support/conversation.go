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
)

// Conversation is one visitor's chat. AgentID is empty while it waits for
// an agent: none was online when it started. A chat a tenant's user started
// from their console names the tenant, and RequesterID is that user's id in
// the tenant's database.
type Conversation struct {
	ID              int64          `json:"id"`
	VisitorName     string         `json:"visitor_name"`
	VisitorEmail    string         `json:"visitor_email"`
	VisitorLanguage string         `json:"visitor_language"`
	AgentID         *int64         `json:"agent_id"`
	TenantID        *int64         `json:"tenant_id"`
	RequesterID     *int64         `json:"-"`
	Status          string         `json:"status"`
	LastMessageAt   *time.Time     `json:"last_message_at"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	Agent           *models.User   `json:"agent,omitzero" model:"belongs_to,foreign_key=agent_id"`
	Tenant          *models.Tenant `json:"tenant,omitzero" model:"belongs_to"`
}

func (Conversation) TableName() string { return "support_conversations" }

// Message is written by the visitor, or by the agent in UserID.
type Message struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversation_id"`
	Sender         string `json:"sender"`
	UserID         *int64 `json:"user_id"`
	Body           string `json:"body"`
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
