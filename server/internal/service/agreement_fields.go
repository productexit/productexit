package service

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/productexit/productexit/server/internal/apierr"
	"github.com/productexit/productexit/server/internal/emailtpl"
	"github.com/productexit/productexit/server/internal/models"
	"github.com/productexit/productexit/server/internal/repos"
)

// Blanks in the deal agreement templates are of three kinds (L-3):
//
//   - party facts (legal names, addresses, company details, the governing law
//     the parties choose), filled in the deal room by the parties before
//     signing and substituted into the text while nothing using them is signed;
//   - counsel wording (every "[...: to be agreed by the parties]"), which only a
//     lawyer can supply and which keeps a document from being signed in
//     production. Since L-3 the templates have none (warranties, liability,
//     disputes and the rest are written out, with defaults the parties can
//     change in writing), but text written from older templates may still
//     carry them until it is reissued;
//   - system values (price, reference, the NDA signer's name and date), filled
//     from the deal's own data.
//
// Nothing here invents legal wording: a party value is a fact one side typed,
// attributed to them and shown to both.

// agreementFieldDef is a blank the parties fill in.
type agreementFieldDef struct {
	key         string
	placeholder string
	label       string
	filler      string // buyer | seller | either
	multiline   bool
	maxLen      int
}

var agreementFieldDefs = []agreementFieldDef{
	{"buyer_legal_name_address", "[BUYER LEGAL NAME AND ADDRESS]", "Buyer's legal name and address", models.FillerBuyer, true, 300},
	{"seller_legal_name_address", "[SELLER LEGAL NAME AND ADDRESS]", "Seller's legal name and address", models.FillerSeller, true, 300},
	{"company_legal_name", "[COMPANY LEGAL NAME]", "Company legal name", models.FillerSeller, false, 160},
	{"company_registration_number", "[COMPANY REGISTRATION NUMBER]", "Company registration number", models.FillerSeller, false, 60},
	{"jurisdiction_of_registration", "[JURISDICTION OF REGISTRATION]", "Where the company is registered", models.FillerSeller, false, 120},
	{"shares_sold", "[NUMBER AND CLASS OF SHARES, AND THE PERCENTAGE OF THE COMPANY THEY REPRESENT]",
		"Shares being sold (number, class and percentage of the company)", models.FillerEither, false, 200},
	{"target_close_date", "[TARGET CLOSE DATE]", "Target close date", models.FillerEither, false, 60},
	{"governing_law", placeholderLaw, "Governing law (country, and state or province)", models.FillerEither, false, 120},
}

// letterBlanks are party blanks of the letter of intent and its amendments,
// filled by editing the letter rather than in the agreement fields.
var letterBlanks = []string{"[governing law]", "[target close date]", "[new end date]"}

func agreementFieldDefFor(key string) (agreementFieldDef, bool) {
	i := slices.IndexFunc(agreementFieldDefs, func(d agreementFieldDef) bool { return d.key == key })
	if i < 0 {
		return agreementFieldDef{}, false
	}
	return agreementFieldDefs[i], true
}

// classifyBlank says what kind of blank text is.
func classifyBlank(text string) models.AgreementBlank {
	for _, d := range agreementFieldDefs {
		if d.placeholder == text {
			return models.AgreementBlank{Text: text, Class: models.BlankParty, FieldKey: d.key}
		}
	}
	if slices.Contains(letterBlanks, text) {
		return models.AgreementBlank{Text: text, Class: models.BlankParty}
	}
	if toBeAgreedPlaceholder.MatchString(text) {
		return models.AgreementBlank{Text: text, Class: models.BlankCounsel}
	}
	return models.AgreementBlank{Text: text, Class: models.BlankSystem}
}

// findBlanks lists the template blanks in a document, in order, once each.
func findBlanks(text string) []models.AgreementBlank {
	type hit struct {
		at   int
		text string
	}
	var hits []hit
	for _, m := range toBeAgreedPlaceholder.FindAllStringIndex(text, -1) {
		hits = append(hits, hit{m[0], text[m[0]:m[1]]})
	}
	for _, p := range templatePlaceholders {
		if i := strings.Index(text, p); i >= 0 {
			hits = append(hits, hit{i, p})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].at < hits[j].at })
	out := []models.AgreementBlank{}
	seen := map[string]bool{}
	for _, h := range hits {
		if !seen[h.text] {
			seen[h.text] = true
			out = append(out, classifyBlank(h.text))
		}
	}
	return out
}

// placeholderError is the DOCUMENT_HAS_PLACEHOLDERS refusal for text: it says
// which blanks remain and whether the parties can fill them. Missing lists
// every blank left.
func placeholderError(text string) *apierr.Error {
	blanks := findBlanks(text)
	var fields, letter, counsel, system []string
	missing := make([]string, 0, len(blanks))
	for _, b := range blanks {
		missing = append(missing, b.Text)
		switch {
		case b.FieldKey != "":
			d, _ := agreementFieldDefFor(b.FieldKey)
			fields = append(fields, strings.ToLower(d.label[:1])+d.label[1:])
		case b.Class == models.BlankParty:
			letter = append(letter, b.Text)
		case b.Class == models.BlankCounsel:
			counsel = append(counsel, b.Text)
		default:
			system = append(system, b.Text)
		}
	}
	msg := "This document can't be signed yet because it still has blanks in [SQUARE BRACKETS]."
	if len(fields) > 0 {
		msg += " You and the other party can fill these in under \"Details for the agreements\" in the deal room: " +
			strings.Join(fields, "; ") + "."
	}
	if len(letter) > 0 {
		msg += " Fill these in on the letter of intent: " + strings.Join(letter, ", ") + "."
	}
	if len(counsel) > 0 {
		msg += " These need wording from a lawyer and can't be filled in by the parties: " + strings.Join(counsel, ", ") +
			". Contact Product Exit."
	} else if len(system) > 0 {
		msg += " These come from the deal itself: " + strings.Join(system, ", ") + ". Contact Product Exit."
	}
	e := apierr.New(http.StatusConflict, CodeDocumentHasPlaceholders, msg)
	e.Missing = missing
	return e
}

// applyAgreementFields substitutes the parties' values into an agreement.
// Addresses typed on several lines are joined with commas.
func applyAgreementFields(body string, values map[string]repos.AgreementFieldValue) string {
	for _, d := range agreementFieldDefs {
		if v, ok := values[d.key]; ok && v.Value != "" {
			body = strings.ReplaceAll(body, d.placeholder, strings.Join(strings.Split(v.Value, "\n"), ", "))
		}
	}
	return body
}

// cleanFieldValue tidies a typed value: no control characters, no square
// brackets (a value must never look like a blank), trimmed lines.
func cleanFieldValue(d agreementFieldDef, raw string) (string, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
				return ' '
			}
			return r
		}, line)
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	sep := "\n"
	if !d.multiline {
		sep = " "
	}
	value := strings.Join(lines, sep)
	if strings.ContainsAny(value, "[]") {
		return "", apierr.Validation("Leave out square brackets.")
	}
	if len(lines) > 6 {
		return "", apierr.Validation(d.label + " can have at most 6 lines.")
	}
	if err := checkLen(d.label, value, 0, d.maxLen); err != nil {
		return "", err
	}
	return value, nil
}

// agreementFields lists the party blanks in a deal's agreements, with who
// filled each one and whether a signature has locked it.
func agreementFields(ctx context.Context, db repos.DBTX, d models.Deal, agreements []models.Agreement) ([]models.AgreementField, error) {
	terms, err := agreementTerms(ctx, db, d)
	if err != nil {
		return nil, err
	}
	values, err := repos.AgreementFieldValues(ctx, db, d.ID)
	if err != nil {
		return nil, err
	}
	out := []models.AgreementField{}
	for _, def := range agreementFieldDefs {
		f := models.AgreementField{Key: def.key, Label: def.label, Filler: def.filler, Multiline: def.multiline, Agreements: []string{}}
		for _, a := range agreements {
			if a.Kind == models.AgreementLOI || !strings.Contains(AgreementText(a.Kind, terms), def.placeholder) {
				continue
			}
			f.Agreements = append(f.Agreements, a.Kind)
			if a.BuyerSignedAt != nil || a.SellerSignedAt != nil {
				f.Locked = true
			}
		}
		if len(f.Agreements) == 0 {
			continue
		}
		if v, ok := values[def.key]; ok {
			role, at := v.EnteredRole, v.UpdatedAt
			f.Value, f.EnteredByRole, f.EnteredByName, f.UpdatedAt = v.Value, &role, v.EnteredName, &at
		}
		out = append(out, f)
	}
	return out, nil
}

// fillableStatuses are the stages where the agreements can still be filled in.
var fillableStatuses = []string{models.DealLOI, models.DealDueDiligence, models.DealAwaitingSignatures}

// SetAgreementField stores a party's value for a blank in the deal agreements
// and re-renders every unsigned agreement with it. An empty value clears it.
// A blank can change until anyone signs an agreement that has it; signing
// freezes the text, so an edit never touches anything already signed.
func (s *DealService) SetAgreementField(ctx context.Context, userID, dealID uuid.UUID, key, value string) (models.Deal, error) {
	if err := requireVerifiedEmail(ctx, s.pool, userID); err != nil {
		return models.Deal{}, err
	}
	def, ok := agreementFieldDefFor(key)
	if !ok {
		return models.Deal{}, apierr.NotFound("That blank doesn't exist.")
	}
	value, err := cleanFieldValue(def, value)
	if err != nil {
		return models.Deal{}, err
	}
	return s.transition(ctx, userID, dealID, func(tx pgx.Tx, d models.Deal, role string) error {
		if !slices.Contains(fillableStatuses, d.Status) {
			return apierr.Conflict("The agreements can only be filled in before they are signed.")
		}
		if def.filler != models.FillerEither && def.filler != role {
			return apierr.Forbidden("Only the " + def.filler + " can fill this in.")
		}
		agreements, err := repos.Agreements(ctx, tx, dealID)
		if err != nil {
			return err
		}
		fields, err := agreementFields(ctx, tx, d, agreements)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(fields, func(f models.AgreementField) bool { return f.Key == key })
		if i < 0 {
			return apierr.Validation("This deal's agreements don't have that blank.")
		}
		if fields[i].Locked {
			return apierr.Conflict("An agreement with this blank has been signed, so it can't change.")
		}
		buyerEmail, sellerEmail, err := repos.DealPartyEmails(ctx, tx, dealID)
		if err != nil {
			return err
		}
		value = withoutEmails(value, buyerEmail, sellerEmail)
		if fields[i].Value == value {
			return nil
		}
		if err := repos.SetAgreementFieldValue(ctx, tx, dealID, key, value, userID, role); err != nil {
			return err
		}
		if err := writeAgreements(ctx, tx, dealID, false); err != nil {
			return err
		}
		data := map[string]any{"field": key, "label": def.label, "role": role, "cleared": value == ""}
		if err := repos.AddDealEvent(ctx, tx, dealID, &userID, models.EventAgreementFieldSet, data); err != nil {
			return err
		}
		return repos.AddAudit(ctx, tx, userID, "deal.agreement_field_set", "deal", dealID, map[string]any{"field": key})
	})
}

// AgreementReissue is what an admin reissue did.
type AgreementReissue struct {
	Checked  int         `json:"checked"`
	Reissued []uuid.UUID `json:"reissued"`
}

// ReissueAgreements rewrites the unsigned agreements of deals where no money
// has moved from the current templates, after the templates change. It uses
// the same rules as the repair on opening a deal: only stages before funding
// with no live escrow transaction, signed text never changes (an agreement
// either party has signed keeps its text), and both parties are told. With
// dealID it handles that deal only. actorID is the admin, recorded in the
// audit log for each deal changed.
func (s *DealService) ReissueAgreements(ctx context.Context, actorID uuid.UUID, dealID *uuid.UUID) (AgreementReissue, error) {
	out := AgreementReissue{Reissued: []uuid.UUID{}}
	var ids []uuid.UUID
	if dealID != nil {
		if _, err := repos.GetDeal(ctx, s.pool, *dealID); err != nil {
			if errors.Is(err, repos.ErrNotFound) {
				return out, errDealNotFound
			}
			return out, err
		}
		ids = []uuid.UUID{*dealID}
	} else {
		var err error
		if ids, err = repos.DealsBeforeMoney(ctx, s.pool, repairableStatuses); err != nil {
			return out, err
		}
	}
	for _, id := range ids {
		out.Checked++
		// Agreements with no text first, exactly as a party opening the deal would.
		if err := s.repairAgreements(ctx, id); err != nil {
			return out, err
		}
		changed, err := s.reissueOne(ctx, actorID, id)
		if err != nil {
			return out, err
		}
		if changed {
			out.Reissued = append(out.Reissued, id)
		}
	}
	return out, nil
}

func (s *DealService) reissueOne(ctx context.Context, actorID, dealID uuid.UUID) (bool, error) {
	changed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		d, err := repos.LockDeal(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if !slices.Contains(repairableStatuses, d.Status) {
			return nil
		}
		if d.Status == models.DealAwaitingFunding {
			if _, err := repos.LiveEscrow(ctx, tx, dealID); err == nil {
				return nil
			} else if !errors.Is(err, repos.ErrNotFound) {
				return err
			}
		}
		before, err := repos.Agreements(ctx, tx, dealID)
		if err != nil {
			return err
		}
		if err := writeAgreements(ctx, tx, dealID, false); err != nil {
			return err
		}
		after, err := repos.Agreements(ctx, tx, dealID)
		if err != nil {
			return err
		}
		var kinds []string
		for i, a := range after {
			if i < len(before) && before[i].Kind == a.Kind && before[i].Body != a.Body {
				kinds = append(kinds, a.Kind)
			}
		}
		if len(kinds) == 0 {
			return nil
		}
		changed = true
		data := map[string]any{"agreements": kinds}
		if err := repos.AddDealEvent(ctx, tx, dealID, nil, models.EventAgreementsUpdated, data); err != nil {
			return err
		}
		if err := repos.AddAudit(ctx, tx, actorID, "deal.agreements_reissued", "deal", dealID, data); err != nil {
			return err
		}
		return notifyDeal(ctx, tx, dealID, dealNote{
			key: emailtpl.DealAgreementsUpdated, to: []string{"buyer", "seller"}, suffix: eventSuffix(),
			title: "Agreement wording updated for {Listing}",
			body:  "Product Exit updated agreements nobody has signed yet. Read them again before you sign.",
		})
	})
	return changed, err
}
