package models

import (
	"time"
)

// ManualQueueItem is a row of qa_manual_queue. A run waiting for manual QA.
type ManualQueueItem struct {
	ID        string     `gorm:"column:id;primaryKey"`
	ProjectID string     `gorm:"column:project_id"`
	RunID     string     `gorm:"column:run_id"`
	State     string     `gorm:"column:state"`
	SLADueAt  *time.Time `gorm:"column:sla_due_at"`
	Assignee  *string    `gorm:"column:assignee"`
	Origin    string     `gorm:"column:origin;default:agent"`
	Overall   *string    `gorm:"column:overall"`
	TicketRef *string    `gorm:"column:ticket_ref"`
	CreatedAt time.Time  `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (ManualQueueItem) TableName() string { return "qa_manual_queue" }

// ManualReview is a row of qa_manual_reviews. One manual review of a queued run.
type ManualReview struct {
	ID          string     `gorm:"column:id;primaryKey"`
	QueueID     string     `gorm:"column:queue_id"`
	RunID       string     `gorm:"column:run_id"`
	ProjectID   string     `gorm:"column:project_id"`
	Actor       string     `gorm:"column:actor"`
	Overall     *string    `gorm:"column:overall"`
	Comment     *string    `gorm:"column:comment"`
	SubmittedAt *time.Time `gorm:"column:submitted_at"`
	CreatedAt   time.Time  `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (ManualReview) TableName() string { return "qa_manual_reviews" }

// ManualACResult is a row of qa_manual_ac_results. The mark a reviewer gave one acceptance criterion.
type ManualACResult struct {
	ID       string  `gorm:"column:id;primaryKey"`
	ReviewID string  `gorm:"column:review_id"`
	ACID     string  `gorm:"column:ac_id"`
	Status   string  `gorm:"column:status;default:untested"`
	Comment  *string `gorm:"column:comment"`
}

// TableName returns the table the model maps to.
func (ManualACResult) TableName() string { return "qa_manual_ac_results" }

// ManualEvidence is a row of qa_manual_evidence. An evidence file uploaded by a reviewer.
type ManualEvidence struct {
	ID          string    `gorm:"column:id;primaryKey"`
	ReviewID    string    `gorm:"column:review_id"`
	ACID        *string   `gorm:"column:ac_id"`
	Kind        string    `gorm:"column:kind"`
	Filename    string    `gorm:"column:filename"`
	ContentType string    `gorm:"column:content_type"`
	Bytes       int64     `gorm:"column:bytes"`
	SHA256      string    `gorm:"column:sha256"`
	ObjectKey   string    `gorm:"column:object_key"`
	Caption     *string   `gorm:"column:caption"`
	UploadedBy  string    `gorm:"column:uploaded_by"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime"`
}

// TableName returns the table the model maps to.
func (ManualEvidence) TableName() string { return "qa_manual_evidence" }
