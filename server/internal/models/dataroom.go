package models

import (
	"time"

	"github.com/google/uuid"
)

// Data-room folder access levels.
const (
	AccessNDA        = "nda"
	AccessLOI        = "loi"
	AccessSellerOnly = "seller_only"
)

// DataRoomAccessLevels is every folder access level.
var DataRoomAccessLevels = []string{AccessNDA, AccessLOI, AccessSellerOnly}

// How a buyer opened a file.
const (
	DataRoomView     = "view"
	DataRoomDownload = "download"
)

// Due-diligence question statuses.
const (
	QuestionOpen     = "open"
	QuestionAnswered = "answered"
	QuestionClosed   = "closed"
)

// StandardFolders is the diligence set seeded for every product, in order.
var StandardFolders = []string{
	"Financials",
	"Metrics",
	"Customers",
	"Product & Tech",
	"Legal",
	"Marketing",
	"Operations",
}

// Limits for the data room.
const (
	MaxDataRoomBytes   = 50 << 20
	MaxDataRoomFolders = 30
	MaxDataRoomFiles   = 200
	MaxQuestionChars   = 4000
	MaxAnswerChars     = 8000
	MaxAnswerFiles     = 10
)

// DataRoomFile is one uploaded document. Versions are older copies the seller replaced.
type DataRoomFile struct {
	ID         uuid.UUID      `json:"id"`
	Name       string         `json:"name"`
	Mime       string         `json:"mime"`
	Size       int64          `json:"size"`
	SHA256     string         `json:"sha256"`
	UploadedBy uuid.UUID      `json:"uploadedBy"`
	CreatedAt  time.Time      `json:"createdAt"`
	New        bool           `json:"new"`
	Versions   []DataRoomFile `json:"versions,omitempty"`
}

// DataRoomGrant is one buyer a seller let into a folder by hand.
type DataRoomGrant struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// DataRoomFolder is one section of a product's data room.
type DataRoomFolder struct {
	ID       uuid.UUID       `json:"id"`
	Name     string          `json:"name"`
	Position int             `json:"position"`
	Access   string          `json:"access"`
	ViewOnly bool            `json:"viewOnly"`
	Files    []DataRoomFile  `json:"files"`
	Grants   []DataRoomGrant `json:"grants,omitempty"`
}

// DataRoomPerson is someone the seller can grant access to.
type DataRoomPerson struct {
	UserID      uuid.UUID `json:"userId"`
	DisplayName string    `json:"displayName"`
	Reason      string    `json:"reason"`
}

// DataRoomFileStat is one file in the seller's per-buyer activity table.
type DataRoomFileStat struct {
	FileID    uuid.UUID `json:"fileId"`
	Name      string    `json:"name"`
	Views     int       `json:"views"`
	Downloads int       `json:"downloads"`
	LastAt    time.Time `json:"lastAt"`
}

// DataRoomActivity is one buyer's use of the data room.
type DataRoomActivity struct {
	UserID      uuid.UUID          `json:"userId"`
	DisplayName string             `json:"displayName"`
	FilesViewed int                `json:"filesViewed"`
	Downloads   int                `json:"downloads"`
	LastVisit   *time.Time         `json:"lastVisit"`
	Files       []DataRoomFileStat `json:"files"`
}

// DDQuestionFile is a data-room file attached to an answer.
type DDQuestionFile struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Mime string    `json:"mime"`
	Size int64     `json:"size"`
}

// DDQuestion is one due-diligence question. Only the asking buyer and the seller see it.
type DDQuestion struct {
	ID         uuid.UUID        `json:"id"`
	DealID     *uuid.UUID       `json:"dealId"`
	AskedBy    uuid.UUID        `json:"askedBy"`
	AskerName  string           `json:"askerName"`
	FolderID   *uuid.UUID       `json:"folderId"`
	FolderName string           `json:"folderName"`
	Question   string           `json:"question"`
	Answer     string           `json:"answer"`
	AnsweredAt *time.Time       `json:"answeredAt"`
	Status     string           `json:"status"`
	CreatedAt  time.Time        `json:"createdAt"`
	Files      []DDQuestionFile `json:"files"`
}

// DataRoom is a product's diligence material as one viewer may see it.
type DataRoom struct {
	ProductID  uuid.UUID          `json:"productId"`
	NDAMode    string             `json:"ndaMode"`
	Hint       string             `json:"hint"`
	CanAsk     bool               `json:"canAsk"`
	Folders    []DataRoomFolder   `json:"folders"`
	Questions  []DDQuestion       `json:"questions"`
	Candidates []DataRoomPerson   `json:"candidates,omitempty"`
	Activity   []DataRoomActivity `json:"activity,omitempty"`
}
