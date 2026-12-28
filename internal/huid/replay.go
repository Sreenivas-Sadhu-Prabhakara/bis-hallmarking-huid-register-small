package huid

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Problem severities.
const (
	// SevError: the register would be inconsistent. A new one refuses the entry.
	SevError = "error"
	// SevOwn: wrong for the entry it is about. Refused when that entry is the
	// one being recorded; a standing flag when a later correction caused it.
	SevOwn = "own"
	// SevWarn: something for a person to look at. Never refuses.
	SevWarn = "warn"
)

// Problem is something replay found, tied to the entry it is about.
type Problem struct {
	Seq      int    `json:"seq"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
}

// PieceState is a piece as the register now has it.
type PieceState struct {
	ID         int     `json:"id"` // the Seq of the entry that logged it
	Piece      Piece   `json:"piece"`
	Status     string  `json:"status"`
	HUID       string  `json:"huid,omitempty"`
	Lot        int     `json:"lot,omitempty"`
	SentOn     Date    `json:"sentOn,omitempty"`
	ReturnedOn Date    `json:"returnedOn,omitempty"`
	FailReason string  `json:"failReason,omitempty"`
	Sale       *Sale   `json:"sale,omitempty"`
	SaleSeq    int     `json:"saleSeq,omitempty"`
	Corrected  bool    `json:"corrected"`
	Verdict    Verdict `json:"verdict"`
	DaysAtAHC  int     `json:"daysAtAhc,omitempty"`
	LoggedAt   string  `json:"loggedAt"`
}

// ReturnState is one return of a lot, with the entry it came from.
type ReturnState struct {
	Seq    int    `json:"seq"`
	Return Return `json:"return"`
}

// LotState is a lot as the register now has it.
type LotState struct {
	ID           int           `json:"id"`
	Lot          Lot           `json:"lot"`
	Returns      []ReturnState `json:"returns"`
	Outstanding  []int         `json:"outstanding"`
	ChargedPaise int64         `json:"chargedPaise"`
	ChargedKnown bool          `json:"chargedKnown"` // every return gave a charge
	// PiecesBack counts the pieces in the returns so far, and SharePaise is the
	// charge per piece back, rounded half-up: what was charged is for what came
	// back, so a partial return is never spread over pieces still at the AHC.
	PiecesBack int   `json:"piecesBack"`
	SharePaise int64 `json:"sharePaise"`
}

// State is everything derived from the register. Nothing in it is stored.
type State struct {
	Pieces   []*PieceState `json:"pieces"`
	Lots     []*LotState   `json:"lots"`
	Settings Settings      `json:"settings"`
	Problems []Problem     `json:"problems"`
	byID     map[int]*PieceState
	lotByID  map[int]*LotState
}

func (st *State) add(seq int, sev, format string, args ...any) {
	st.Problems = append(st.Problems, Problem{seq, sev, fmt.Sprintf(format, args...)})
}

// Piece returns a piece by id, or nil.
func (st *State) Piece(id int) *PieceState { return st.byID[id] }

// LotByID returns a lot by id, or nil.
func (st *State) LotByID(id int) *LotState { return st.lotByID[id] }

// Replay derives the state from the entries. Each original entry is applied
// at its own position in the register, in the form its latest correction
// gives it, so a correction recorded late gives the same result as one made
// in time. Entries that break a rule are reported and not applied.
func Replay(entries []Entry, today Date) *State {
	st := &State{Pieces: []*PieceState{}, Lots: []*LotState{}, Problems: []Problem{},
		Settings: DefaultSettings(), byID: map[int]*PieceState{}, lotByID: map[int]*LotState{}}

	kindOf := map[int]string{}
	latest := map[int]Entry{}
	for _, e := range entries {
		if e.Supersedes == 0 {
			kindOf[e.Seq] = e.Kind
			continue
		}
		k, ok := kindOf[e.Supersedes]
		switch {
		case !ok:
			st.add(e.Seq, SevError, "entry #%d corrects #%d, which is not an earlier original entry", e.Seq, e.Supersedes)
		case k != e.Kind:
			st.add(e.Seq, SevError, "entry #%d corrects #%d but is a %s, not a %s", e.Seq, e.Supersedes, e.Kind, k)
		case strings.TrimSpace(e.Reason) == "":
			st.add(e.Seq, SevError, "entry #%d is a correction with no reason given", e.Seq)
		case e.Kind == KindSettings:
			st.add(e.Seq, SevError, "settings are not corrected: record new settings instead")
		case !e.Void && (e.Kind == KindLot || e.Kind == KindSale):
			st.add(e.Seq, SevError, "a %s is corrected by voiding it and recording it again", e.Kind)
		default:
			latest[e.Supersedes] = e
		}
	}

	for _, orig := range entries {
		if orig.Supersedes != 0 {
			continue
		}
		e := orig
		corrected := false
		if c, ok := latest[orig.Seq]; ok {
			e, corrected = c, true
		}
		if e.Void {
			continue
		}
		seq := orig.Seq
		recorded := dayOf(e.RecordedAt, today)
		switch orig.Kind {
		case KindPiece:
			st.applyPiece(seq, e, corrected)
		case KindLot:
			st.applyLot(seq, e, recorded)
		case KindReturn:
			st.applyReturn(seq, e, recorded)
		case KindSale:
			st.applySale(seq, e, recorded)
		case KindSettings:
			if e.Settings == nil {
				st.add(seq, SevError, "settings entry #%d is empty", seq)
				continue
			}
			if msg := checkSettings(*e.Settings); msg != "" {
				st.add(seq, SevError, "%s", msg)
				continue
			}
			st.Settings = *e.Settings
		default:
			st.add(seq, SevError, "entry #%d has unknown kind %q", seq, orig.Kind)
		}
	}

	for _, p := range st.Pieces {
		p.Verdict = Judge(p.Piece, p.Status, p.HUID, st.Settings)
		if p.Status == StAtAHC {
			p.DaysAtAHC = DaysBetween(p.SentOn, today)
		}
	}
	st.lookAlikes()
	return st
}

func dayOf(rfc string, today Date) Date {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return today
	}
	return t.Local().Format("2006-01-02")
}

func checkSettings(s Settings) string {
	for _, v := range []string{s.DistrictCovered, s.NineCarat} {
		if v != "yes" && v != "no" && v != "unknown" {
			return fmt.Sprintf("setting %q is not yes, no or unknown", v)
		}
	}
	if s.TurnoverLimitPaise <= 0 || s.WeightLimitMg <= 0 || s.FeePerArticlePaise < 0 || s.FeeMinimumPaise < 0 {
		return "a threshold or fee in the settings is zero or negative"
	}
	if s.TurnoverPaise != nil && *s.TurnoverPaise < 0 {
		return "turnover cannot be negative"
	}
	return ""
}

// CheckPiece validates a piece's own fields.
func CheckPiece(p Piece) []string {
	var bad []string
	if KeyOf(p.Tag) == "" {
		bad = append(bad, "a piece needs a tag with at least one letter or digit")
	}
	if strings.TrimSpace(p.Description) == "" {
		bad = append(bad, "a piece needs a description")
	}
	if _, ok := GradeByCode(p.Grade); !ok {
		bad = append(bad, fmt.Sprintf("grade %q is not one of the BIS gold grades", p.Grade))
	}
	if p.GrossMg <= 0 || p.NetMg <= 0 {
		bad = append(bad, "gross and net weight must both be more than nought")
	} else if p.NetMg > p.GrossMg {
		bad = append(bad, fmt.Sprintf("net weight %s is more than gross %s", Grams(p.NetMg), Grams(p.GrossMg)))
	}
	switch p.ArticleType {
	case TypeNone, TypeKundan, TypeWatch:
	case TypeOther:
		if strings.TrimSpace(p.Exemption) == "" {
			bad = append(bad, "say which exemption applies")
		}
	default:
		bad = append(bad, fmt.Sprintf("article type %q is not known", p.ArticleType))
	}
	switch p.Origin {
	case "unmarked", "legacy":
		if p.HUID != "" {
			bad = append(bad, "a HUID is recorded only for a piece that already carries one")
		}
	case "huid":
		if _, err := CheckHUID(p.HUID); err != nil {
			bad = append(bad, err.Error())
		}
	default:
		bad = append(bad, fmt.Sprintf("stock origin %q is not known", p.Origin))
	}
	return bad
}

func (st *State) applyPiece(seq int, e Entry, corrected bool) {
	if e.Piece == nil {
		st.add(seq, SevError, "piece entry #%d is empty", seq)
		return
	}
	p := *e.Piece
	if bad := CheckPiece(p); len(bad) > 0 {
		st.add(seq, SevError, "piece #%d: %s", seq, strings.Join(bad, "; "))
		return
	}
	for _, other := range st.Pieces {
		if KeyOf(other.Piece.Tag) == KeyOf(p.Tag) {
			st.add(seq, SevError, "tag %q is the same as tag %q of piece #%d once case, spaces and punctuation are ignored", p.Tag, other.Piece.Tag, other.ID)
			return
		}
	}
	ps := &PieceState{ID: seq, Piece: p, Corrected: corrected, LoggedAt: e.RecordedAt}
	switch p.Origin {
	case "unmarked":
		ps.Status = StPending
	case "legacy":
		ps.Status = StLegacy
	case "huid":
		h, _ := CheckHUID(p.HUID)
		if !st.huidFree(seq, h, 0) {
			return
		}
		ps.Status, ps.HUID = StHallmarked, h
	}
	st.Pieces = append(st.Pieces, ps)
	st.byID[seq] = ps
}

// huidFree refuses a HUID already on a piece in stock and flags one on a sold
// piece (a buy-back carries the HUID it was sold with).
func (st *State) huidFree(seq int, h string, self int) bool {
	for _, o := range st.Pieces {
		if o.ID == self || o.HUID != h {
			continue
		}
		if o.Status == StSold {
			st.add(seq, SevWarn, "HUID %s is also on piece #%d (tag %s), sold on %s: right only if this is that piece bought back", h, o.ID, o.Piece.Tag, o.Sale.SoldOn)
			continue
		}
		st.add(seq, SevError, "HUID %s is already recorded on piece #%d (tag %s); a HUID is unique to one article", h, o.ID, o.Piece.Tag)
		return false
	}
	return true
}

func (st *State) applyLot(seq int, e Entry, recorded Date) {
	if e.Lot == nil {
		st.add(seq, SevError, "lot entry #%d is empty", seq)
		return
	}
	l := *e.Lot
	switch {
	case strings.TrimSpace(l.AHC) == "":
		st.add(seq, SevError, "lot #%d: name the hallmarking centre", seq)
		return
	case len(l.Pieces) == 0:
		st.add(seq, SevError, "lot #%d has no pieces", seq)
		return
	case l.SentOn == "" || l.SentOn > recorded:
		st.add(seq, SevError, "lot #%d: sent date %q is missing or later than the day it was recorded", seq, l.SentOn)
		return
	case l.ExpectedFeePaise != LotFee(len(l.Pieces), l.FeePerArticlePaise, l.FeeMinimumPaise):
		st.add(seq, SevError, "lot #%d: its expected fee does not match its own fee figures", seq)
		return
	}
	seen := map[int]bool{}
	for _, id := range l.Pieces {
		p := st.byID[id]
		switch {
		case seen[id]:
			st.add(seq, SevError, "lot #%d lists piece #%d twice", seq, id)
			return
		case p == nil:
			st.add(seq, SevError, "lot #%d lists piece #%d, which is not on the register", seq, id)
			return
		case p.Status != StPending && p.Status != StLegacy && p.Status != StFailed:
			st.add(seq, SevError, "lot #%d: piece #%d (tag %s) is %s, so it cannot be sent", seq, id, p.Piece.Tag, p.Status)
			return
		}
		seen[id] = true
	}
	for _, id := range l.Pieces {
		p := st.byID[id]
		p.Status, p.Lot, p.SentOn, p.ReturnedOn, p.FailReason = StAtAHC, seq, l.SentOn, "", ""
	}
	ls := &LotState{ID: seq, Lot: l, Returns: []ReturnState{}, Outstanding: append([]int{}, l.Pieces...), ChargedKnown: true}
	st.Lots = append(st.Lots, ls)
	st.lotByID[seq] = ls
}

func (st *State) applyReturn(seq int, e Entry, recorded Date) {
	if e.Return == nil {
		st.add(seq, SevError, "return entry #%d is empty", seq)
		return
	}
	r := *e.Return
	ls := st.lotByID[r.Lot]
	switch {
	case ls == nil:
		st.add(seq, SevError, "return #%d is for lot #%d, which is not on the register", seq, r.Lot)
		return
	case r.ReturnedOn == "" || r.ReturnedOn < ls.Lot.SentOn || r.ReturnedOn > recorded:
		st.add(seq, SevError, "return #%d: returned date %q must be between the sent date %s and the day it was recorded", seq, r.ReturnedOn, ls.Lot.SentOn)
		return
	case len(r.Outcomes) == 0:
		st.add(seq, SevError, "return #%d records no pieces", seq)
		return
	case r.ChargedPaise != nil && *r.ChargedPaise < 0:
		st.add(seq, SevError, "return #%d: the charge cannot be negative", seq)
		return
	}
	seen := map[int]bool{}
	for i, o := range r.Outcomes {
		p := st.byID[o.Piece]
		switch {
		case seen[o.Piece]:
			st.add(seq, SevError, "return #%d lists piece #%d twice", seq, o.Piece)
			return
		case p == nil || p.Status != StAtAHC || p.Lot != r.Lot:
			st.add(seq, SevError, "return #%d: piece #%d is not waiting in lot #%d", seq, o.Piece, r.Lot)
			return
		}
		seen[o.Piece] = true
		switch o.Result {
		case "hallmarked":
			h, err := CheckHUID(o.HUID)
			if err != nil {
				st.add(seq, SevError, "return #%d, piece #%d (tag %s): %v", seq, o.Piece, p.Piece.Tag, err)
				return
			}
			for _, prior := range r.Outcomes[:i] {
				if NormaliseHUID(prior.HUID) == h {
					st.add(seq, SevError, "return #%d gives HUID %s to two pieces", seq, h)
					return
				}
			}
			if !st.huidFree(seq, h, o.Piece) {
				return
			}
		case "failed":
			if strings.TrimSpace(o.Reason) == "" {
				st.add(seq, SevError, "return #%d, piece #%d: say why the AHC did not hallmark it", seq, o.Piece)
				return
			}
		default:
			st.add(seq, SevError, "return #%d, piece #%d: result %q is not hallmarked or failed", seq, o.Piece, o.Result)
			return
		}
	}
	for _, o := range r.Outcomes {
		p := st.byID[o.Piece]
		p.ReturnedOn = r.ReturnedOn
		if o.Result == "hallmarked" {
			p.Status, p.HUID = StHallmarked, NormaliseHUID(o.HUID)
		} else {
			p.Status, p.FailReason = StFailed, o.Reason
		}
	}
	left := ls.Outstanding[:0]
	for _, id := range ls.Outstanding {
		if !seen[id] {
			left = append(left, id)
		}
	}
	ls.Outstanding = left
	ls.Returns = append(ls.Returns, ReturnState{seq, r})
	if r.ChargedPaise == nil {
		ls.ChargedKnown = false
	} else {
		ls.ChargedPaise += *r.ChargedPaise
	}
	ls.PiecesBack += len(r.Outcomes)
	ls.SharePaise = 0
	if ls.ChargedKnown {
		n := int64(ls.PiecesBack)
		ls.SharePaise = (2*ls.ChargedPaise + n) / (2 * n)
	}
}

func (st *State) applySale(seq int, e Entry, recorded Date) {
	if e.Sale == nil {
		st.add(seq, SevError, "sale entry #%d is empty", seq)
		return
	}
	s := *e.Sale
	p := st.byID[s.Piece]
	switch {
	case p == nil:
		st.add(seq, SevError, "sale #%d is of piece #%d, which is not on the register", seq, s.Piece)
		return
	case p.Status == StSold || p.Status == StAtAHC:
		st.add(seq, SevError, "sale #%d: piece #%d (tag %s) is %s, not in stock", seq, s.Piece, p.Piece.Tag, p.Status)
		return
	case strings.TrimSpace(s.Bill) == "":
		st.add(seq, SevError, "sale #%d needs the bill number", seq)
		return
	case s.SoldOn == "" || s.SoldOn > recorded:
		st.add(seq, SevError, "sale #%d: sold date %q is missing or later than the day it was recorded", seq, s.SoldOn)
		return
	case s.ChargePaise < 0:
		st.add(seq, SevError, "sale #%d: the hallmarking charge cannot be negative", seq)
		return
	}
	v := Judge(p.Piece, p.Status, p.HUID, st.Settings)
	if !v.MaySell {
		st.add(seq, SevOwn, "sale #%d (bill %s) of piece #%d (tag %s): %s", seq, s.Bill, p.ID, p.Piece.Tag, v.Summary)
	}
	if want := Disclosure(p.Piece, p.Status, p.HUID, s.ChargePaise, v); s.Disclosure != "" && s.Disclosure != want {
		st.add(seq, SevWarn, "bill %s (sale #%d) was printed from the record as it then stood; a later correction changed it. The bill said:\n%s\nThe record now gives:\n%s", s.Bill, seq, s.Disclosure, want)
	}
	p.Status, p.Sale, p.SaleSeq = StSold, &s, seq
}

// lookAlikes flags HUIDs and tags that differ only by characters easy to
// misread, so a person compares them before trusting either.
func (st *State) lookAlikes() {
	type item struct {
		id  int
		val string
	}
	byFold := map[string][]item{}
	for _, p := range st.Pieces {
		if p.HUID != "" {
			byFold[LookAlike(p.HUID)] = append(byFold[LookAlike(p.HUID)], item{p.ID, p.HUID})
		}
	}
	keys := make([]string, 0, len(byFold))
	for k := range byFold {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		items := byFold[k]
		distinct := map[string]bool{}
		for _, it := range items {
			distinct[it.val] = true
		}
		if len(distinct) < 2 {
			continue
		}
		var parts []string
		for _, it := range items {
			parts = append(parts, fmt.Sprintf("%s on piece #%d", it.val, it.id))
		}
		st.add(items[len(items)-1].id, SevWarn, "HUIDs that look alike on a loupe: %s. Check each against the piece.", strings.Join(parts, ", "))
	}
}
