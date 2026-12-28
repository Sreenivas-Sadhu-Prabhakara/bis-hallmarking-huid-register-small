package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/bis-hallmarking-huid-register-small/internal/huid"
)

const (
	maxBodyBytes  = 1 << 20 // entries are small
	maxPhotoBytes = 3 << 20 // the interface shrinks photos well under this
)

// Server is the local web interface and JSON API over one Store. Same origin
// only; no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/entries", s.handleEntries)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/sale-preview", s.handleSalePreview)
	s.mux.HandleFunc("GET /api/photo", s.handleGetPhoto)
	s.mux.HandleFunc("GET /api/register.csv", s.handleCSV)
	s.mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.mux.HandleFunc("POST /api/photo", s.handlePutPhoto)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A write must carry a content type no plain web form can send, so a page in
	// another tab cannot post into this register without a CORS preflight.
	if r.Method == http.MethodPost {
		ct := r.Header.Get("Content-Type")
		if !strings.HasPrefix(ct, "application/json") && ct != "image/jpeg" && ct != "image/png" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON, or a JPEG or PNG photo"))
			return
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

type counts struct {
	Pieces, InStock, Hallmarked, Pending, Legacy, AtAHC, Failed, Sold, NeedsHallmark, CannotSay, NotRequired int
}

type rulesInfo struct {
	Grades []huid.Grade      `json:"grades"`
	Seeds  map[string]any    `json:"seeds"`
	Src    map[string]string `json:"sources"`
	Lines  map[string]string `json:"lines"`
	Types  map[string]string `json:"articleTypes"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"today": s.today(), "dataFile": s.store.Path()}
	s.store.Read(func(b *Book, chain *huid.ChainBreak) {
		st := huid.Replay(b.Entries, s.today())
		var c counts
		for _, p := range st.Pieces {
			c.Pieces++
			switch p.Status {
			case huid.StHallmarked:
				c.Hallmarked++
			case huid.StPending:
				c.Pending++
			case huid.StLegacy:
				c.Legacy++
			case huid.StAtAHC:
				c.AtAHC++
			case huid.StFailed:
				c.Failed++
			case huid.StSold:
				c.Sold++
			}
			if p.Status != huid.StSold && p.Status != huid.StAtAHC {
				c.InStock++
			}
			switch p.Verdict.Code {
			case huid.VNeedsHallmark:
				c.NeedsHallmark++
			case huid.VCannotSay:
				c.CannotSay++
			case huid.VNotRequired:
				c.NotRequired++
			}
		}
		out["state"], out["counts"], out["chain"], out["entries"] = st, c, chain, len(b.Entries)
	})
	out["rules"] = rulesInfo{
		Grades: huid.Grades,
		Seeds: map[string]any{"feePerArticlePaise": huid.SeedFeePerArticlePaise, "feeMinimumPaise": huid.SeedFeeMinimumPaise,
			"turnoverLimitPaise": huid.SeedTurnoverLimitPaise, "weightLimitMg": huid.SeedWeightLimitMg, "districtOrder": huid.SeedDistrictOrder},
		Src: map[string]string{"grades": huid.SrcGrades, "nine": huid.SrcNine, "jewel": huid.SrcJewel, "guide": huid.SrcGuide,
			"fees": huid.SrcFees, "district": huid.SrcDistrict, "oldStock": huid.SrcOldStock},
		Lines: map[string]string{"verify": huid.VerifyLine, "app": huid.VerifyApp, "huidBill": huid.HUIDBillNote},
		Types: map[string]string{huid.TypeNone: huid.ArticleTypeLabel(huid.TypeNone), huid.TypeKundan: huid.ArticleTypeLabel(huid.TypeKundan),
			huid.TypeWatch: huid.ArticleTypeLabel(huid.TypeWatch), huid.TypeOther: huid.ArticleTypeLabel(huid.TypeOther)},
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
	var out []huid.Entry
	s.store.Read(func(b *Book, _ *huid.ChainBreak) { out = append([]huid.Entry{}, b.Entries...) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var n int
	s.store.Read(func(b *Book, _ *huid.ChainBreak) { n = len(b.Entries) })
	writeJSON(w, http.StatusOK, map[string]any{"break": s.store.VerifyFile(), "entries": n})
}

// ---------- the request shapes: numbers arrive as the text the person typed ----------

type pieceIn struct {
	Tag, Description, Grade, Gross, Net, ArticleType, Exemption, Origin, HUID, PhotoSHA, Note string
}
type lotIn struct {
	AHC, SentOn, Request string
	Pieces               []int
}
type outcomeIn struct {
	Piece                int
	Result, HUID, Reason string
}
type returnIn struct {
	Lot                         int
	ReturnedOn, Charged, Report string
	Outcomes                    []outcomeIn
}
type saleIn struct {
	Piece                int
	SoldOn, Bill, Charge string
}
type settingsIn struct {
	Shop, District, DistrictCovered, DistrictOrder, DistrictCheckedOn          string
	Turnover, TurnoverLimit, WeightLimit, NineCarat, FeePerArticle, FeeMinimum string
}
type entryIn struct {
	Kind       string
	Supersedes int
	Void       bool
	Reason     string
	Piece      *pieceIn
	Lot        *lotIn
	Return     *returnIn
	Sale       *saleIn
	Settings   *settingsIn
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var in entryIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	e, err := s.build(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	saved, warn, err := s.store.Append(e, s.now())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if warn == nil {
		warn = []huid.Problem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": saved, "warnings": warn})
}

// build turns the typed request into an entry, refusing anything unparseable
// with a message that says what was typed.
func (s *Server) build(in entryIn) (huid.Entry, error) {
	e := huid.Entry{Kind: in.Kind, Supersedes: in.Supersedes, Void: in.Void, Reason: in.Reason}
	if in.Supersedes < 0 {
		return e, errors.New("supersedes must name an entry")
	}
	if in.Void {
		if in.Supersedes == 0 {
			return e, errors.New("say which entry is being voided")
		}
		return e, nil
	}
	today := s.today()
	var err error
	switch in.Kind {
	case huid.KindPiece:
		if in.Piece == nil {
			return e, errors.New("no piece given")
		}
		p := in.Piece
		gross, err1 := huid.ParseGrams(p.Gross)
		net, err2 := huid.ParseGrams(p.Net)
		if err := errors.Join(err1, err2); err != nil {
			return e, err
		}
		piece := huid.Piece{Tag: strings.TrimSpace(p.Tag), Description: strings.TrimSpace(p.Description), Grade: p.Grade,
			GrossMg: gross, NetMg: net, ArticleType: p.ArticleType, Exemption: strings.TrimSpace(p.Exemption), Origin: p.Origin,
			PhotoSHA: p.PhotoSHA, Note: strings.TrimSpace(p.Note)}
		if piece.ArticleType != huid.TypeOther {
			piece.Exemption = ""
		}
		if p.Origin == "huid" {
			if piece.HUID, err = huid.CheckHUID(p.HUID); err != nil {
				return e, err
			}
		}
		if piece.PhotoSHA != "" {
			found := false
			s.store.Read(func(b *Book, _ *huid.ChainBreak) { _, found = b.Photos[piece.PhotoSHA] })
			if !found {
				return e, errors.New("the photo was not saved: add it again")
			}
		}
		if bad := huid.CheckPiece(piece); len(bad) > 0 {
			return e, errors.New(strings.Join(bad, "; "))
		}
		e.Piece = &piece
	case huid.KindLot:
		if in.Lot == nil {
			return e, errors.New("no lot given")
		}
		sent, err := huid.CheckDate(in.Lot.SentOn, today)
		if err != nil {
			return e, err
		}
		e.Lot = &huid.Lot{AHC: strings.TrimSpace(in.Lot.AHC), SentOn: sent, Pieces: in.Lot.Pieces, Request: strings.TrimSpace(in.Lot.Request)}
	case huid.KindReturn:
		if in.Return == nil {
			return e, errors.New("no return given")
		}
		ret, err := huid.CheckDate(in.Return.ReturnedOn, today)
		if err != nil {
			return e, err
		}
		rt := &huid.Return{Lot: in.Return.Lot, ReturnedOn: ret, Report: strings.TrimSpace(in.Return.Report), Outcomes: []huid.Outcome{}}
		if strings.TrimSpace(in.Return.Charged) != "" {
			c, err := huid.ParseRupees(in.Return.Charged)
			if err != nil {
				return e, err
			}
			rt.ChargedPaise = &c
		}
		for _, o := range in.Return.Outcomes {
			oc := huid.Outcome{Piece: o.Piece, Result: o.Result, Reason: strings.TrimSpace(o.Reason)}
			if o.Result == "hallmarked" {
				if oc.HUID, err = huid.CheckHUID(o.HUID); err != nil {
					return e, fmt.Errorf("piece #%d: %w", o.Piece, err)
				}
			}
			rt.Outcomes = append(rt.Outcomes, oc)
		}
		e.Return = rt
	case huid.KindSale:
		if in.Sale == nil {
			return e, errors.New("no sale given")
		}
		sold, err := huid.CheckDate(in.Sale.SoldOn, today)
		if err != nil {
			return e, err
		}
		var charge int64
		if strings.TrimSpace(in.Sale.Charge) != "" {
			if charge, err = huid.ParseRupees(in.Sale.Charge); err != nil {
				return e, err
			}
		}
		e.Sale = &huid.Sale{Piece: in.Sale.Piece, SoldOn: sold, Bill: strings.TrimSpace(in.Sale.Bill), ChargePaise: charge}
	case huid.KindSettings:
		if in.Settings == nil {
			return e, errors.New("no settings given")
		}
		st, err := settingsFrom(*in.Settings, today)
		if err != nil {
			return e, err
		}
		e.Settings = &st
	default:
		return e, fmt.Errorf("%q is not a kind of entry", in.Kind)
	}
	return e, nil
}

func settingsFrom(in settingsIn, today string) (huid.Settings, error) {
	out := huid.Settings{Shop: strings.TrimSpace(in.Shop), District: strings.TrimSpace(in.District),
		DistrictCovered: in.DistrictCovered, DistrictOrder: strings.TrimSpace(in.DistrictOrder), NineCarat: in.NineCarat}
	var errs []error
	if strings.TrimSpace(in.DistrictCheckedOn) != "" {
		d, err := huid.CheckDate(in.DistrictCheckedOn, today)
		errs = append(errs, err)
		out.DistrictCheckedOn = d
	}
	if strings.TrimSpace(in.Turnover) != "" {
		t, err := huid.ParseRupees(in.Turnover)
		errs = append(errs, err)
		out.TurnoverPaise = &t
	}
	var err error
	out.TurnoverLimitPaise, err = huid.ParseRupees(in.TurnoverLimit)
	errs = append(errs, err)
	out.WeightLimitMg, err = huid.ParseGrams(in.WeightLimit)
	errs = append(errs, err)
	out.FeePerArticlePaise, err = huid.ParseRupees(in.FeePerArticle)
	errs = append(errs, err)
	out.FeeMinimumPaise, err = huid.ParseRupees(in.FeeMinimum)
	errs = append(errs, err)
	for _, v := range []string{out.DistrictCovered, out.NineCarat} {
		if v != "yes" && v != "no" && v != "unknown" {
			errs = append(errs, fmt.Errorf("%q is not yes, no or unknown", v))
		}
	}
	return out, errors.Join(errs...)
}

// handleSalePreview shows the disclosure and verdict before anything is recorded.
func (s *Server) handleSalePreview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("piece"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("choose a piece"))
		return
	}
	var charge int64
	if raw := strings.TrimSpace(r.URL.Query().Get("charge")); raw != "" {
		if charge, err = huid.ParseRupees(raw); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	var out map[string]any
	s.store.Read(func(b *Book, _ *huid.ChainBreak) {
		st := huid.Replay(b.Entries, s.today())
		p := st.Piece(id)
		if p == nil {
			return
		}
		out = map[string]any{"verdict": p.Verdict, "disclosure": ""}
		if p.Verdict.MaySell { // no bill text for a piece that may not be sold
			out["disclosure"] = huid.Disclosure(p.Piece, p.Status, p.HUID, charge, p.Verdict)
		}
	})
	if out == nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("piece #%d is not on the register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutPhoto(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxPhotoBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(raw) > maxPhotoBytes {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("the photo is over 3 MB"))
		return
	}
	if !bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF}) && !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		writeError(w, http.StatusBadRequest, errors.New("the photo is not a JPEG or PNG"))
		return
	}
	sha, err := s.store.PutPhoto(raw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sha": sha})
}

func (s *Server) handleGetPhoto(w http.ResponseWriter, r *http.Request) {
	var enc string
	s.store.Read(func(b *Book, _ *huid.ChainBreak) { enc = b.Photos[r.URL.Query().Get("sha")] })
	raw, err := base64.StdEncoding.DecodeString(enc)
	if enc == "" || err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(raw))
	_, _ = w.Write(raw)
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	var err error
	s.store.Read(func(b *Book, _ *huid.ChainBreak) { err = huid.WriteCSV(&buf, huid.Replay(b.Entries, s.today())) })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="hallmarking-register.csv"`)
	_, _ = w.Write(buf.Bytes())
}

func decodeBody(r *http.Request, target any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
