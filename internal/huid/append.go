package huid

import (
	"errors"
	"strings"
	"time"
)

// Append records one new entry after entries. It numbers, timestamps and
// seals it, fills what the tool derives (a lot's fee snapshot, a sale's
// disclosure), and replays the register with it. If that brings a new
// error — or a new problem about the entry itself — nothing is recorded and
// the error says why. Other new problems come back as warnings to show.
func Append(entries []Entry, cand Entry, now time.Time) (Entry, []Problem, error) {
	today := now.Format("2006-01-02")
	before := Replay(entries, today)

	cand.Format = EntryFormat
	cand.Seq = len(entries) + 1
	cand.RecordedAt = now.UTC().Format(time.RFC3339)
	cand.Reason = strings.TrimSpace(cand.Reason)
	if cand.Supersedes == 0 && (cand.Void || cand.Reason != "") {
		return Entry{}, nil, errors.New("only a correction can void an entry or carry a reason")
	}
	if cand.Supersedes == 0 && cand.Kind == KindLot && cand.Lot != nil {
		cand.Lot.FeePerArticlePaise = before.Settings.FeePerArticlePaise
		cand.Lot.FeeMinimumPaise = before.Settings.FeeMinimumPaise
		cand.Lot.ExpectedFeePaise = LotFee(len(cand.Lot.Pieces), cand.Lot.FeePerArticlePaise, cand.Lot.FeeMinimumPaise)
	}
	if cand.Supersedes == 0 && cand.Kind == KindSale && cand.Sale != nil {
		if p := before.Piece(cand.Sale.Piece); p != nil {
			v := Judge(p.Piece, p.Status, p.HUID, before.Settings)
			cand.Sale.Disclosure = Disclosure(p.Piece, p.Status, p.HUID, cand.Sale.ChargePaise, v)
			cand.Sale.VerdictShown = v.Summary
		}
	}
	prev := ""
	if len(entries) > 0 {
		prev = entries[len(entries)-1].Hash
	}
	cand = Seal(cand, prev)

	next := append(append([]Entry{}, entries...), cand)
	after := Replay(next, today)

	old := map[Problem]bool{}
	for _, p := range before.Problems {
		old[p] = true
	}
	own := cand.Seq
	if cand.Supersedes != 0 {
		own = cand.Supersedes
	}
	var refuse []string
	var warn []Problem
	for _, p := range after.Problems {
		if old[p] {
			continue
		}
		if p.Severity == SevError || (p.Severity == SevOwn && (p.Seq == own || p.Seq == cand.Seq)) {
			refuse = append(refuse, p.Text)
			continue
		}
		warn = append(warn, p)
	}
	if len(refuse) > 0 {
		return Entry{}, nil, errors.New("not recorded: " + strings.Join(refuse, "; "))
	}
	return cand, warn, nil
}
