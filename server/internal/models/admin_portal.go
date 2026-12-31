package models

import (
	"time"

	"github.com/productexit/productexit/server/internal/emailtpl"
)

// SuspensionResult is the outcome of suspending or reinstating an account.
// The state change always happens; the email can fail separately.
type SuspensionResult struct {
	User AdminUser `json:"user"`
	// EmailSent is true when the notice was handed to the mail server.
	EmailSent bool `json:"emailSent"`
	// EmailError explains why it wasn't, in words an admin can act on.
	EmailError string `json:"emailError"`
}

// IntegrationSetting is one editable credential. Secret values are never sent:
// Hint shows at most the last four characters.
type IntegrationSetting struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Help   string `json:"help"`
	Secret bool   `json:"secret"`
	// Source is database, environment, or unset.
	Source string `json:"source"`
	Set    bool   `json:"set"`
	// Value is the current value of a non-secret setting, else empty.
	Value string `json:"value"`
	Hint  string `json:"hint"`
}

// IntegrationGroup is the settings for one provider.
type IntegrationGroup struct {
	ID       string               `json:"id"`
	Label    string               `json:"label"`
	Help     string               `json:"help"`
	Settings []IntegrationSetting `json:"settings"`
}

// IntegrationList is everything the integrations page shows.
type IntegrationList struct {
	Groups []IntegrationGroup `json:"groups"`
	// StorageKeyDedicated is false while the encryption key falls back to the JWT secret.
	StorageKeyDedicated bool `json:"storageKeyDedicated"`
}

// EmailVariable is a placeholder an email may use.
type EmailVariable struct {
	Name string `json:"name"`
	Help string `json:"help"`
}

// EmailTemplateView is one email with its default and current text.
type EmailTemplateView struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Group is the heading it is listed under.
	Group          string          `json:"group"`
	Variables      []EmailVariable `json:"variables"`
	Subject        string          `json:"subject"`
	Body           string          `json:"body"`
	DefaultSubject string          `json:"defaultSubject"`
	DefaultBody    string          `json:"defaultBody"`
	// Blocks is the layout. For an email that is only text, it is the layout
	// it is sent with.
	Blocks        []emailtpl.Block `json:"blocks"`
	DefaultBlocks []emailtpl.Block `json:"defaultBlocks"`
	// BlocksSaved means Blocks is its own layout, saved or built in, so a
	// save without blocks is refused.
	BlocksSaved bool       `json:"blocksSaved"`
	Editable    bool       `json:"editable"`
	Customized  bool       `json:"customized"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

// EmailTemplateList is every email, plus whether sending is set up.
type EmailTemplateList struct {
	Templates       []EmailTemplateView `json:"templates"`
	EmailConfigured bool                `json:"emailConfigured"`
}

// EmailPreview is a template filled with sample data.
type EmailPreview struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
	HTML    string `json:"html"`
}

// EmailFont is a typeface emails can use.
type EmailFont struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// EmailDesignView is the shared look of every email.
type EmailDesignView struct {
	Design        emailtpl.Design `json:"design"`
	DefaultDesign emailtpl.Design `json:"defaultDesign"`
	Fonts         []EmailFont     `json:"fonts"`
	Customized    bool            `json:"customized"`
	UpdatedAt     *time.Time      `json:"updatedAt"`
}

// TestEmailResult says where a test email went.
type TestEmailResult struct {
	SentTo string `json:"sentTo"`
}
