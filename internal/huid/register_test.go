package huid

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

type book struct {
	t   *testing.T
	es  []Entry
	now time.Time
}

func newBook(t *testing.T) *book { return &book{t: t, now: t0} }

func (b *book) try(e Entry) ([]Problem, error) {
	b.now = b.now.Add(time.Minute)
	got, warn, err := Append(b.es, e, b.now)
	if err == nil {
		b.es = append(b.es, got)
	}
	return warn, err
}

func (b *book) must(e Entry) int {
	b.t.Helper()
	if _, err := b.try(e); err != nil {
		b.t.Fatalf("append %s: %v", e.Kind, err)
	}
	return len(b.es)
}

func (b *book) state() *State { return Replay(b.es, b.now.Format("2006-01-02")) }

func gold(tag string, grossMg int64) Piece {
	return Piece{Tag: tag, Description: "bangle", Grade: "22K", GrossMg: grossMg, NetMg: grossMg, ArticleType: TypeNone, Origin: "unmarked"}
}

func covered() Settings {
	s := DefaultSettings()
	s.DistrictCovered, s.NineCarat = "yes", "yes"
	big := int64(5_00_00_000_00)
	s.TurnoverPaise = &big
	return s
}

func i64(v int64) *int64 { return &v }

// Mislead 1: a verdict given without the facts it depends on.
func TestVerdictNeedsTheShopsAnswers(t *testing.T) {
	p := gold("A1", 10_000)
	v := Judge(p, StPending, "", DefaultSettings())
	if v.Code != VCannotSay || v.MaySell || len(v.Missing) != 2 {
		t.Fatalf("unanswered settings gave %+v", v)
	}
	if v := Judge(p, StPending, "", covered()); v.Code != VNeedsHallmark || v.MaySell {
		t.Fatalf("covered shop, ordinary 10 g piece: %+v", v)
	}
	s := covered()
	s.DistrictCovered = "no"
	if v := Judge(p, StPending, "", s); v.Code != VNotRequired || !v.MaySell || !strings.Contains(v.Reasons[0], "not a district") {
		t.Fatalf("uncovered district: %+v", v)
	}
	s = covered()
	s.TurnoverPaise = i64(SeedTurnoverLimitPaise) // exactly Rs 40 lakh is "up to"
	if v := Judge(p, StPending, "", s); v.Code != VNotRequired {
		t.Fatalf("turnover at the limit: %+v", v)
	}
	s.TurnoverPaise = i64(SeedTurnoverLimitPaise + 1)
	if v := Judge(p, StPending, "", s); v.Code != VNeedsHallmark {
		t.Fatalf("turnover one paisa over: %+v", v)
	}
}

func TestWeightExemptionBoundaryIsGrossAndStrict(t *testing.T) {
	s := covered()
	if v := Judge(gold("A", 1_999), StPending, "", s); v.Code != VNotRequired {
		t.Fatalf("1.999 g: %+v", v)
	}
	if v := Judge(gold("A", 2_000), StPending, "", s); v.Code != VNeedsHallmark {
		t.Fatalf("2.000 g is not under 2 g: %+v", v)
	}
	p := gold("A", 2_400)
	p.NetMg = 1_800 // net under 2 g, gross not: judged on gross
	if v := Judge(p, StPending, "", s); v.Code != VNeedsHallmark {
		t.Fatalf("net under 2 g but gross over: %+v", v)
	}
}

func TestArticleExemptionsAndNineCarat(t *testing.T) {
	s := covered()
	p := gold("K", 30_000)
	p.ArticleType = TypeKundan
	if v := Judge(p, StPending, "", s); v.Code != VNotRequired {
		t.Fatalf("kundan: %+v", v)
	}
	p.ArticleType, p.Exemption = TypeOther, "export order to buyer spec"
	v := Judge(p, StPending, "", s)
	if v.Code != VNotRequired || !strings.Contains(v.Reasons[0], "not checked") {
		t.Fatalf("other exemption must say it is unchecked: %+v", v)
	}
	nine := gold("N", 5_000)
	nine.Grade = "9K"
	s.NineCarat = "unknown"
	if v := Judge(nine, StPending, "", s); v.Code != VCannotSay {
		t.Fatalf("9K unsettled: %+v", v)
	}
	s.NineCarat = "no"
	if v := Judge(nine, StPending, "", s); v.Code != VNotRequired {
		t.Fatalf("9K voluntary: %+v", v)
	}
}

// Mislead 3: legacy stock (old hallmark, no HUID) read as hallmarked.
func TestLegacyIsNotHallmarked(t *testing.T) {
	b := newBook(t)
	b.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	p := gold("L1", 8_000)
	p.Origin = "legacy"
	id := b.must(Entry{Kind: KindPiece, Piece: &p})
	ps := b.state().Piece(id)
	if ps.Status != StLegacy || ps.Verdict.Code != VNeedsHallmark || !strings.Contains(strings.Join(ps.Verdict.Reasons, " "), "re-hallmarked") {
		t.Fatalf("legacy piece: %+v", ps)
	}
	if _, err := b.try(Entry{Kind: KindSale, Sale: &Sale{Piece: id, SoldOn: "2026-12-20", Bill: "B1"}}); err == nil {
		t.Fatal("sold a legacy piece that needs a HUID")
	}
}

func ptr[T any](v T) *T { return &v }

// The whole journey: log, send, return with HUIDs and a failure, sell.
func TestLotJourneyAndFees(t *testing.T) {
	b := newBook(t)
	b.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	a := b.must(Entry{Kind: KindPiece, Piece: ptr(gold("A1", 10_000))})
	c := b.must(Entry{Kind: KindPiece, Piece: ptr(gold("A2", 12_000))})
	lot := b.must(Entry{Kind: KindLot, Lot: &Lot{AHC: "Centre X", SentOn: "2026-12-20", Pieces: []int{a, c}}})
	l := b.state().LotByID(lot)
	if l.Lot.ExpectedFeePaise != 200_00 {
		t.Fatalf("two pieces at Rs 75 is Rs 150, under the Rs 200 minimum: got %d", l.Lot.ExpectedFeePaise)
	}
	// A settings change after sending must not rewrite what the lot was expected to cost.
	s := covered()
	s.FeePerArticlePaise = 100_00
	b.must(Entry{Kind: KindSettings, Settings: &s})
	if got := b.state().LotByID(lot).Lot.ExpectedFeePaise; got != 200_00 {
		t.Fatalf("fee changed after the fact: %d", got)
	}
	if _, err := b.try(Entry{Kind: KindSale, Sale: &Sale{Piece: a, SoldOn: "2026-12-20", Bill: "B1"}}); err == nil {
		t.Fatal("sold a piece that is at the AHC")
	}
	// Partial return: one hallmarked, nothing for the other yet.
	b.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", ChargedPaise: i64(100_00),
		Outcomes: []Outcome{{Piece: a, Result: "hallmarked", HUID: "ab12c3"}}}})
	st := b.state()
	if st.Piece(a).Status != StHallmarked || st.Piece(a).HUID != "AB12C3" || st.Piece(c).Status != StAtAHC {
		t.Fatalf("after partial return: %+v / %+v", st.Piece(a), st.Piece(c))
	}
	if got := st.LotByID(lot).Outstanding; len(got) != 1 || got[0] != c {
		t.Fatalf("outstanding: %v", got)
	}
	// Mislead 2: the same HUID on a second piece.
	if _, err := b.try(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20",
		Outcomes: []Outcome{{Piece: c, Result: "hallmarked", HUID: "AB12C3"}}}}); err == nil || !strings.Contains(err.Error(), "already recorded") {
		t.Fatalf("duplicate HUID: %v", err)
	}
	b.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", ChargedPaise: i64(100_00),
		Outcomes: []Outcome{{Piece: c, Result: "failed", Reason: "purity short"}}}})
	st = b.state()
	if st.Piece(c).Verdict.Code != VFailed || st.Piece(c).Verdict.MaySell {
		t.Fatalf("failed piece verdict: %+v", st.Piece(c).Verdict)
	}
	if l := st.LotByID(lot); l.ChargedPaise != 200_00 || !l.ChargedKnown || len(l.Outstanding) != 0 {
		t.Fatalf("lot charged: %+v", l)
	}
	sale := b.must(Entry{Kind: KindSale, Sale: &Sale{Piece: a, SoldOn: "2026-12-20", Bill: "INV-7", ChargePaise: 75_00}})
	d := b.es[sale-1].Sale.Disclosure
	for _, want := range []string{"Net weight of gold: 10.000 g", "Purity: 22 carat, fineness 916", "HUID AB12C3", "Hallmarking charges: Rs 75.00", "any of the BIS recognized"} {
		if !strings.Contains(d, want) {
			t.Errorf("disclosure lacks %q:\n%s", want, d)
		}
	}
	if _, err := b.try(Entry{Kind: KindSale, Sale: &Sale{Piece: a, SoldOn: "2026-12-20", Bill: "INV-8"}}); err == nil {
		t.Fatal("sold the same piece twice")
	}
	if Verify(b.es) != nil {
		t.Fatal("a good chain does not verify")
	}
}

func TestLotFeeMinimum(t *testing.T) {
	for _, c := range []struct {
		n    int
		want int64
	}{{0, 0}, {1, 200_00}, {2, 200_00}, {3, 225_00}, {10, 750_00}} {
		if got := LotFee(c.n, 75_00, 200_00); got != c.want {
			t.Errorf("%d articles: %d, want %d", c.n, got, c.want)
		}
	}
}

func TestTagsTypedTwoWaysAreOnePiece(t *testing.T) {
	b := newBook(t)
	b.must(Entry{Kind: KindPiece, Piece: ptr(gold("B-101", 5_000))})
	if _, err := b.try(Entry{Kind: KindPiece, Piece: ptr(gold("b 101", 5_000))}); err == nil {
		t.Fatal("B-101 and b 101 became two pieces")
	}
}

func TestLookAlikeHUIDsAreFlagged(t *testing.T) {
	b := newBook(t)
	p := gold("A", 5_000)
	p.Origin, p.HUID = "huid", "AB1O23"
	b.must(Entry{Kind: KindPiece, Piece: &p})
	q := gold("B", 5_000)
	q.Origin, q.HUID = "huid", "AB1023"
	warn, err := b.try(Entry{Kind: KindPiece, Piece: &q})
	if err != nil || len(warn) == 0 || !strings.Contains(warn[0].Text, "look alike") {
		t.Fatalf("look-alike not flagged: %v %v", warn, err)
	}
}

// Mislead 5: a correction recorded late must give the same register as one
// recorded in order (trap 16).
func TestLateCorrectionEqualsInOrder(t *testing.T) {
	inOrder := newBook(t)
	inOrder.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	p := inOrder.must(Entry{Kind: KindPiece, Piece: ptr(gold("A1", 10_000))})
	inOrder.must(Entry{Kind: KindPiece, Supersedes: p, Reason: "weighed again", Piece: ptr(gold("A1", 10_250))})
	lot := inOrder.must(Entry{Kind: KindLot, Lot: &Lot{AHC: "X", SentOn: "2026-12-20", Pieces: []int{p}}})
	r := inOrder.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", Outcomes: []Outcome{{Piece: p, Result: "hallmarked", HUID: "ZZ0001"}}}})
	inOrder.must(Entry{Kind: KindReturn, Supersedes: r, Reason: "HUID misread", Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", Outcomes: []Outcome{{Piece: p, Result: "hallmarked", HUID: "ZZ0007"}}}})

	late := newBook(t)
	late.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	p2 := late.must(Entry{Kind: KindPiece, Piece: ptr(gold("A1", 10_000))})
	lot2 := late.must(Entry{Kind: KindLot, Lot: &Lot{AHC: "X", SentOn: "2026-12-20", Pieces: []int{p2}}})
	r2 := late.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot2, ReturnedOn: "2026-12-20", Outcomes: []Outcome{{Piece: p2, Result: "hallmarked", HUID: "ZZ0001"}}}})
	late.must(Entry{Kind: KindReturn, Supersedes: r2, Reason: "HUID misread", Return: &Return{Lot: lot2, ReturnedOn: "2026-12-20", Outcomes: []Outcome{{Piece: p2, Result: "hallmarked", HUID: "ZZ0007"}}}})
	late.must(Entry{Kind: KindPiece, Supersedes: p2, Reason: "weighed again", Piece: ptr(gold("A1", 10_250))})

	a, b := inOrder.state().Piece(p), late.state().Piece(p2)
	if a.Piece != b.Piece || a.HUID != b.HUID || a.Status != b.Status || a.HUID != "ZZ0007" || a.Piece.GrossMg != 10_250 {
		t.Fatalf("in order %+v\nlate %+v", a, b)
	}
	// The superseded entries are still in the register: nothing was edited.
	if late.es[r2-1].Return.Outcomes[0].HUID != "ZZ0001" {
		t.Fatal("the original entry was changed")
	}
}

// Trap 24: a correction after a sale names the bill it no longer matches.
func TestCorrectionAfterSaleIsNamed(t *testing.T) {
	b := newBook(t)
	b.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	p := b.must(Entry{Kind: KindPiece, Piece: ptr(gold("S1", 1_800))}) // under 2 g: exempt
	b.must(Entry{Kind: KindSale, Sale: &Sale{Piece: p, SoldOn: "2026-12-20", Bill: "B9"}})
	warn, err := b.try(Entry{Kind: KindPiece, Supersedes: p, Reason: "scale was off", Piece: ptr(gold("S1", 2_300))})
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, w := range warn {
		joined += w.Text + "\n"
	}
	if !strings.Contains(joined, "bill B9") || !strings.Contains(joined, "Needs a HUID") {
		t.Fatalf("correction did not name the sale it affects:\n%s", joined)
	}
	if len(b.state().Problems) == 0 {
		t.Fatal("the flag does not stand in the register")
	}
}

func TestVoidRulesKeepTheRegisterWhole(t *testing.T) {
	b := newBook(t)
	p := b.must(Entry{Kind: KindPiece, Piece: ptr(gold("V1", 5_000))})
	lot := b.must(Entry{Kind: KindLot, Lot: &Lot{AHC: "X", SentOn: "2026-12-20", Pieces: []int{p}}})
	if _, err := b.try(Entry{Kind: KindPiece, Supersedes: p, Void: true, Reason: "mistake"}); err == nil {
		t.Fatal("voided a piece that a lot still lists")
	}
	if _, err := b.try(Entry{Kind: KindPiece, Supersedes: p, Void: true}); err == nil {
		t.Fatal("a correction with no reason was accepted")
	}
	if _, err := b.try(Entry{Kind: KindLot, Supersedes: lot, Reason: "x", Lot: &Lot{AHC: "Y", SentOn: "2026-12-20", Pieces: []int{p}}}); err == nil {
		t.Fatal("a lot was rewritten instead of voided")
	}
	b.must(Entry{Kind: KindLot, Supersedes: lot, Void: true, Reason: "never sent"})
	if st := b.state().Piece(p); st.Status != StPending {
		t.Fatalf("after voiding its lot the piece is %s", st.Status)
	}
	if _, err := b.try(Entry{Kind: KindPiece, Void: true, Reason: "x"}); err == nil {
		t.Fatal("a void that names nothing was accepted")
	}
}

func TestFutureDatesRefused(t *testing.T) {
	b := newBook(t)
	p := b.must(Entry{Kind: KindPiece, Piece: ptr(gold("F1", 5_000))})
	if _, err := b.try(Entry{Kind: KindLot, Lot: &Lot{AHC: "X", SentOn: "2027-01-05", Pieces: []int{p}}}); err == nil {
		t.Fatal("lot sent in the future")
	}
}

// Mislead 5, tamper: a changed byte in a saved entry is found, and where.
func TestVerifyNamesTheBrokenEntry(t *testing.T) {
	b := newBook(t)
	for _, tag := range []string{"T1", "T2", "T3"} {
		b.must(Entry{Kind: KindPiece, Piece: ptr(gold(tag, 5_000))})
	}
	raw, _ := json.Marshal(b.es)
	raw = []byte(strings.Replace(string(raw), `"grossMg":5000`, `"grossMg":4000`, 1)) // the first entry
	var mutated []Entry
	if err := json.Unmarshal(raw, &mutated); err != nil {
		t.Fatal(err)
	}
	br := Verify(mutated)
	if br == nil || br.Index != 0 || br.Seq != 1 {
		t.Fatalf("break: %+v", br)
	}
	dropped := append([]Entry{b.es[0]}, b.es[2:]...)
	if br := Verify(dropped); br == nil || br.Index != 1 {
		t.Fatalf("a removed entry: %+v", br)
	}
	old := b.es[1]
	old.Format = "huid-entry-v0"
	if br := Verify([]Entry{b.es[0], old}); br == nil || !strings.Contains(br.Why, "format") {
		t.Fatalf("an unknown format: %+v", br)
	}
}

func TestEmptyRegisterIsNotAllClear(t *testing.T) {
	st := Replay(nil, "2026-12-29")
	if len(st.Pieces) != 0 || st.Settings.DistrictCovered != "unknown" || st.Settings.TurnoverPaise != nil {
		t.Fatalf("empty register: %+v", st)
	}
}

func TestCSVGuardsFormulas(t *testing.T) {
	b := newBook(t)
	p := gold("=HYPERLINK(1)", 5_000)
	b.must(Entry{Kind: KindPiece, Piece: &p})
	var out strings.Builder
	if err := WriteCSV(&out, b.state()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "'=HYPERLINK") || !strings.Contains(out.String(), "5.000") {
		t.Fatal(out.String())
	}
}

// Review: the charge offered for the bill was the lot's charge so far divided
// by every piece sent, so two of four pieces back for Rs 150 put Rs 37.50 on
// the bill instead of Rs 75.00. The share is per piece back.
func TestChargeShareIsPerPieceBack(t *testing.T) {
	b := newBook(t)
	b.must(Entry{Kind: KindSettings, Settings: ptr(covered())})
	var ids []int
	for _, tag := range []string{"A1", "A2", "A3", "A4"} {
		ids = append(ids, b.must(Entry{Kind: KindPiece, Piece: ptr(gold(tag, 10_000))}))
	}
	lot := b.must(Entry{Kind: KindLot, Lot: &Lot{AHC: "Centre X", SentOn: "2026-12-20", Pieces: ids}})
	b.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", ChargedPaise: i64(150_00),
		Outcomes: []Outcome{{Piece: ids[0], Result: "hallmarked", HUID: "AB12C3"}, {Piece: ids[1], Result: "hallmarked", HUID: "AB12C4"}}}})
	if l := b.state().LotByID(lot); l.PiecesBack != 2 || l.SharePaise != 75_00 {
		t.Fatalf("partial return: %d back, share %d", l.PiecesBack, l.SharePaise)
	}
	b.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20", ChargedPaise: i64(100_00),
		Outcomes: []Outcome{{Piece: ids[2], Result: "hallmarked", HUID: "AB12C5"}}}})
	if l := b.state().LotByID(lot); l.PiecesBack != 3 || l.SharePaise != 83_33 { // Rs 250 / 3 = 83.333...
		t.Fatalf("after a second return: %d back, share %d", l.PiecesBack, l.SharePaise)
	}
	b.must(Entry{Kind: KindReturn, Return: &Return{Lot: lot, ReturnedOn: "2026-12-20",
		Outcomes: []Outcome{{Piece: ids[3], Result: "failed", Reason: "purity short"}}}})
	if l := b.state().LotByID(lot); l.ChargedKnown || l.SharePaise != 0 {
		t.Fatalf("a return with no charge must not leave a share: %+v", l)
	}
}
