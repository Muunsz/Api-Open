package models

import (
	"time"

	"gorm.io/datatypes"
)

type User struct {
	ID        string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	Email     string    `gorm:"column:email;uniqueIndex" json:"email"`
	Name      *string   `gorm:"column:name" json:"name"`
	AvatarURL *string   `gorm:"column:avatarUrl" json:"avatarUrl"`
	CreatedAt time.Time `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt" json:"updatedAt"`
}

func (User) TableName() string { return "User" }

type Workspace struct {
	ID        string            `gorm:"column:id;primaryKey;type:text" json:"id"`
	Name      string            `gorm:"column:name" json:"name"`
	Summary   *string           `gorm:"column:summary" json:"summary"`
	Readme    *string           `gorm:"column:readme" json:"readme"`
	Type      string            `gorm:"column:type;default:PERSONAL" json:"type"`
	CreatedAt time.Time         `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt time.Time         `gorm:"column:updatedAt" json:"updatedAt"`
	Members   []WorkspaceMember `gorm:"foreignKey:WorkspaceID;references:ID" json:"members,omitempty"`
}

func (Workspace) TableName() string { return "Workspace" }

type WorkspaceMember struct {
	ID          string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID string    `gorm:"column:workspaceId" json:"workspaceId"`
	UserID      string    `gorm:"column:userId" json:"userId"`
	Role        string    `gorm:"column:role;default:EDITOR" json:"role"`
	CreatedAt   time.Time `gorm:"column:createdAt" json:"createdAt"`
	User        *User     `gorm:"foreignKey:UserID;references:ID" json:"user,omitempty"`
}

func (WorkspaceMember) TableName() string { return "WorkspaceMember" }

type WorkspaceInvitation struct {
	ID           string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID  string    `gorm:"column:workspaceId" json:"workspaceId"`
	Email        string    `gorm:"column:email" json:"email"`
	UserID       *string   `gorm:"column:userId" json:"userId"`
	InviterID    string    `gorm:"column:inviterId" json:"inviterId"`
	InviterLabel string    `gorm:"column:inviterLabel" json:"inviterLabel"`
	Role         string    `gorm:"column:role;default:EDITOR" json:"role"`
	Status       string    `gorm:"column:status;default:PENDING" json:"status"`
	CreatedAt    time.Time `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt    time.Time `gorm:"column:updatedAt" json:"updatedAt"`
}

func (WorkspaceInvitation) TableName() string { return "WorkspaceInvitation" }

type Collection struct {
	ID          string         `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID string         `gorm:"column:workspaceId" json:"workspaceId"`
	ParentID    *string        `gorm:"column:parentId" json:"parentId"`
	Name        string         `gorm:"column:name" json:"name"`
	Auth        datatypes.JSON `gorm:"column:auth" json:"auth"`
	Headers     datatypes.JSON `gorm:"column:headers" json:"headers"`
	Variables   datatypes.JSON `gorm:"column:variables" json:"variables"`
	Order       int            `gorm:"column:order" json:"order"`
	CreatedAt   time.Time      `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt   time.Time      `gorm:"column:updatedAt" json:"updatedAt"`
	Requests    []ApiRequest   `gorm:"foreignKey:CollectionID;references:ID" json:"requests,omitempty"`
}

func (Collection) TableName() string { return "Collection" }

type CollectionSnapshot struct {
	ID           string         `gorm:"column:id;primaryKey;type:text" json:"id"`
	CollectionID string         `gorm:"column:collectionId" json:"collectionId"`
	Version      string         `gorm:"column:version" json:"version"`
	Note         *string        `gorm:"column:note" json:"note"`
	Data         datatypes.JSON `gorm:"column:data" json:"data"`
	CreatedAt    time.Time      `gorm:"column:createdAt" json:"createdAt"`
	Collection   *Collection    `gorm:"foreignKey:CollectionID;references:ID" json:"collection,omitempty"`
}

func (CollectionSnapshot) TableName() string { return "CollectionSnapshot" }

type ApiRequest struct {
	ID               string         `gorm:"column:id;primaryKey;type:text" json:"id"`
	CollectionID     string         `gorm:"column:collectionId" json:"collectionId"`
	Name             string         `gorm:"column:name" json:"name"`
	Method           string         `gorm:"column:method;default:GET" json:"method"`
	URL              string         `gorm:"column:url" json:"url"`
	Headers          datatypes.JSON `gorm:"column:headers" json:"headers"`
	QueryParams      datatypes.JSON `gorm:"column:queryParams" json:"queryParams"`
	PathParams       datatypes.JSON `gorm:"column:pathParams" json:"pathParams"`
	Auth             datatypes.JSON `gorm:"column:auth" json:"auth"`
	Body             datatypes.JSON `gorm:"column:body" json:"body"`
	Examples         datatypes.JSON `gorm:"column:examples" json:"examples"`
	Settings         datatypes.JSON `gorm:"column:settings" json:"settings"`
	PreRequestScript *string        `gorm:"column:preRequestScript" json:"preRequestScript"`
	TestScript       *string        `gorm:"column:testScript" json:"testScript"`
	Order            int            `gorm:"column:order" json:"order"`
	CreatedAt        time.Time      `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt        time.Time      `gorm:"column:updatedAt" json:"updatedAt"`
}

func (ApiRequest) TableName() string { return "ApiRequest" }

type Environment struct {
	ID          string         `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID string         `gorm:"column:workspaceId" json:"workspaceId"`
	Name        string         `gorm:"column:name" json:"name"`
	IsGlobal    bool           `gorm:"column:isGlobal" json:"isGlobal"`
	Variables   datatypes.JSON `gorm:"column:variables" json:"variables"`
	CreatedAt   time.Time      `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt   time.Time      `gorm:"column:updatedAt" json:"updatedAt"`
}

func (Environment) TableName() string { return "Environment" }

type RequestHistory struct {
	ID              string         `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID     string         `gorm:"column:workspaceId" json:"workspaceId"`
	UserID          string         `gorm:"column:userId" json:"userId"`
	Method          string         `gorm:"column:method" json:"method"`
	URL             string         `gorm:"column:url" json:"url"`
	StatusCode      *int           `gorm:"column:statusCode" json:"statusCode"`
	DurationMs      *int           `gorm:"column:durationMs" json:"durationMs"`
	RequestSnapshot datatypes.JSON `gorm:"column:requestSnapshot" json:"requestSnapshot"`
	CreatedAt       time.Time      `gorm:"column:createdAt" json:"createdAt"`
}

func (RequestHistory) TableName() string { return "RequestHistory" }

type ActivityLog struct {
	ID          string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	UserID      string    `gorm:"column:user_id" json:"userId"`
	WorkspaceID *string   `gorm:"column:workspace_id" json:"workspaceId"`
	Type        string    `gorm:"column:type" json:"type"`
	Method      *string   `gorm:"column:method" json:"method"`
	URL         *string   `gorm:"column:url" json:"url"`
	StatusCode  *int      `gorm:"column:status_code" json:"statusCode"`
	DurationMs  *int      `gorm:"column:duration_ms" json:"durationMs"`
	Message     string    `gorm:"column:message" json:"message"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (ActivityLog) TableName() string { return "activity_logs" }

type EmailLog struct {
	ID          string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	UserID      *string   `gorm:"column:user_id" json:"userId"`
	WorkspaceID *string   `gorm:"column:workspace_id" json:"workspaceId"`
	To          string    `gorm:"column:to" json:"to"`
	Subject     string    `gorm:"column:subject" json:"subject"`
	Category    string    `gorm:"column:category" json:"category"`
	Status      string    `gorm:"column:status" json:"status"`
	Error       *string   `gorm:"column:error" json:"error"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (EmailLog) TableName() string { return "email_logs" }

type RequestComment struct {
	ID        string    `gorm:"column:id;primaryKey;type:text" json:"id"`
	RequestID string    `gorm:"column:requestId" json:"requestId"`
	UserID    string    `gorm:"column:userId" json:"userId"`
	Content   string    `gorm:"column:content" json:"content"`
	CreatedAt time.Time `gorm:"column:createdAt" json:"createdAt"`
	User      *User     `gorm:"foreignKey:UserID;references:ID" json:"user,omitempty"`
}

func (RequestComment) TableName() string { return "RequestComment" }

type Monitor struct {
	ID              string     `gorm:"column:id;primaryKey;type:text" json:"id"`
	WorkspaceID     string     `gorm:"column:workspaceId" json:"workspaceId"`
	CollectionID    string     `gorm:"column:collectionId" json:"collectionId"`
	Name            string     `gorm:"column:name" json:"name"`
	IntervalMinutes int        `gorm:"column:intervalMinutes" json:"intervalMinutes"`
	Enabled         bool       `gorm:"column:enabled" json:"enabled"`
	LastRunAt       *time.Time `gorm:"column:lastRunAt" json:"lastRunAt"`
	LastStatus      *string    `gorm:"column:lastStatus" json:"lastStatus"`
	LastPassed      int        `gorm:"column:lastPassed" json:"lastPassed"`
	LastFailed      int        `gorm:"column:lastFailed" json:"lastFailed"`
	CreatedAt       time.Time  `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt       time.Time  `gorm:"column:updatedAt" json:"updatedAt"`
}

func (Monitor) TableName() string { return "Monitor" }

type WorkspaceApiKey struct {
	ID          string     `gorm:"column:id;primaryKey" json:"id"`
	WorkspaceID string     `gorm:"column:workspaceId;index" json:"workspaceId"`
	Name        string     `gorm:"column:name" json:"name"`
	KeyPrefix   string     `gorm:"column:keyPrefix" json:"keyPrefix"`
	KeyHash     string     `gorm:"column:keyHash;uniqueIndex" json:"-"`
	Role        string     `gorm:"column:role" json:"role"`
	CreatedBy   string     `gorm:"column:createdBy" json:"createdBy"`
	LastUsedAt  *time.Time `gorm:"column:lastUsedAt" json:"lastUsedAt"`
	CreatedAt   time.Time  `gorm:"column:createdAt" json:"createdAt"`
}

func (WorkspaceApiKey) TableName() string { return "WorkspaceApiKey" }

type CollectionPullRequest struct {
	ID                 string     `gorm:"column:id;primaryKey" json:"id"`
	WorkspaceID        string     `gorm:"column:workspaceId;index" json:"workspaceId"`
	SourceCollectionID string     `gorm:"column:sourceCollectionId" json:"sourceCollectionId"`
	TargetCollectionID string     `gorm:"column:targetCollectionId" json:"targetCollectionID"`
	Title              string     `gorm:"column:title" json:"title"`
	Description        *string    `gorm:"column:description" json:"description"`
	Status             string     `gorm:"column:status" json:"status"` // OPEN, MERGED, CLOSED
	AuthorID           string     `gorm:"column:authorId" json:"authorId"`
	AuthorEmail        string     `gorm:"column:authorEmail" json:"authorEmail"`
	MergedAt           *time.Time `gorm:"column:mergedAt" json:"mergedAt"`
	CreatedAt          time.Time  `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt          time.Time  `gorm:"column:updatedAt" json:"updatedAt"`
}

func (CollectionPullRequest) TableName() string { return "CollectionPullRequest" }

type WorkspaceGrpcMock struct {
	WorkspaceID string         `gorm:"column:workspaceId;primaryKey" json:"workspaceId"`
	Rules       datatypes.JSON `gorm:"column:rules;type:jsonb" json:"rules"`
	UpdatedAt   time.Time      `gorm:"column:updatedAt" json:"updatedAt"`
}

func (WorkspaceGrpcMock) TableName() string { return "WorkspaceGrpcMock" }
