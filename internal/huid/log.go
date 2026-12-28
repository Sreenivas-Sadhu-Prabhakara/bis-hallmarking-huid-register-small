package huid

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// The register is one append-only list of entries. Nothing is edited or
// deleted: a mistake is put right by a new entry that names the one it
// corrects (Supersedes) and either replaces its content or voids it. Every
// entry is hash-chained to the one before, so a changed byte in the saved file
// is found by Verify.

// EntryFormat is the canonical-form tag hashed into every entry. A future
// change to the entry shape gets a new tag; old entries keep hashing as v1.
const EntryFormat = "huid-entry-v1"

// Entry kinds.
const (
	KindPiece    = "piece"
	KindLot      = "lot"
	KindReturn   = "return"
	KindSale     = "sale"
	KindSettings = "settings"
)

// Entry is one line of the register.
type Entry struct {
	Format     string `json:"format"`
	Seq        int    `json:"seq"`        // 1, 2, 3 ... in recording order
	RecordedAt string `json:"recordedAt"` // when the tool wrote it (machine clock), not when the event happened
	Kind       string `json:"kind"`
	// Supersedes is the Seq of the ORIGINAL entry this one corrects. A
	// correction of a correction still names the original; the latest wins.
	Supersedes int    `json:"supersedes,omitempty"`
	Void       bool   `json:"void,omitempty"`
	Reason     string `json:"reason,omitempty"`

	Piece    *Piece    `json:"piece,omitempty"`
	Lot      *Lot      `json:"lot,omitempty"`
	Return   *Return   `json:"return,omitempty"`
	Sale     *Sale     `json:"sale,omitempty"`
	Settings *Settings `json:"settings,omitempty"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Piece is one article as logged.
type Piece struct {
	Tag         string `json:"tag"`
	Description string `json:"description"`
	Grade       string `json:"grade"` // a Grades code
	GrossMg     int64  `json:"grossMg"`
	NetMg       int64  `json:"netMg"` // gold only, after stones etc.
	ArticleType string `json:"articleType"`
	Exemption   string `json:"exemption,omitempty"` // the shop's words, for TypeOther
	// Origin: "unmarked" (never hallmarked), "legacy" (old hallmark, no
	// HUID) or "huid" (already carries a HUID, e.g. bought in).
	Origin   string `json:"origin"`
	HUID     string `json:"huid,omitempty"` // only for Origin "huid"
	PhotoSHA string `json:"photoSha,omitempty"`
	Note     string `json:"note,omitempty"`
}

// Lot is one submission to an Assaying & Hallmarking Centre.
type Lot struct {
	AHC     string `json:"ahc"`
	SentOn  Date   `json:"sentOn"`
	Pieces  []int  `json:"pieces"` // piece ids
	Request string `json:"request,omitempty"`
	// The fee figures in force when the lot was sent, copied in so a later
	// settings change cannot rewrite what this lot was expected to cost.
	FeePerArticlePaise int64 `json:"feePerArticlePaise"`
	FeeMinimumPaise    int64 `json:"feeMinimumPaise"`
	ExpectedFeePaise   int64 `json:"expectedFeePaise"`
}

// Outcome is what came back for one piece.
type Outcome struct {
	Piece  int    `json:"piece"`
	Result string `json:"result"` // "hallmarked" | "failed"
	HUID   string `json:"huid,omitempty"`
	Reason string `json:"reason,omitempty"` // for failed
}

// Return is one return from a lot; a lot may come back in parts.
type Return struct {
	Lot          int       `json:"lot"`
	ReturnedOn   Date      `json:"returnedOn"`
	Outcomes     []Outcome `json:"outcomes"`
	ChargedPaise *int64    `json:"chargedPaise,omitempty"` // excluding tax; nil when not known
	Report       string    `json:"report,omitempty"`       // AHC report or invoice number
}

// Sale is a piece leaving stock, with the disclosure as printed.
type Sale struct {
	Piece        int    `json:"piece"`
	SoldOn       Date   `json:"soldOn"`
	Bill         string `json:"bill"`
	ChargePaise  int64  `json:"hallmarkingChargePaise"`
	Disclosure   string `json:"disclosure"` // filled by the tool, frozen
	VerdictShown string `json:"verdict"`    // the verdict at the moment of sale, frozen
}

// Settings is the shop's own answers. The latest settings entry is in force
// from its position in the register onwards.
type Settings struct {
	Shop               string `json:"shop"`
	District           string `json:"district"`
	DistrictCovered    string `json:"districtCovered"` // yes | no | unknown
	DistrictOrder      string `json:"districtOrder"`
	DistrictCheckedOn  Date   `json:"districtCheckedOn,omitempty"`
	TurnoverPaise      *int64 `json:"turnoverPaise,omitempty"` // last financial year; nil = not given
	TurnoverLimitPaise int64  `json:"turnoverLimitPaise"`
	WeightLimitMg      int64  `json:"weightLimitMg"`
	NineCarat          string `json:"nineCaratCompulsory"` // yes | no | unknown
	FeePerArticlePaise int64  `json:"feePerArticlePaise"`
	FeeMinimumPaise    int64  `json:"feeMinimumPaise"`
}

// DefaultSettings is what applies before the shop has said anything: every
// question unanswered, every figure from rules.go.
func DefaultSettings() Settings {
	return Settings{
		DistrictCovered:    "unknown",
		DistrictOrder:      SeedDistrictOrder,
		TurnoverLimitPaise: SeedTurnoverLimitPaise,
		WeightLimitMg:      SeedWeightLimitMg,
		NineCarat:          "unknown",
		FeePerArticlePaise: SeedFeePerArticlePaise,
		FeeMinimumPaise:    SeedFeeMinimumPaise,
	}
}

// HashOf is the entry's hash: sha256 over the previous hash and the entry's
// canonical JSON with its own Hash left empty.
func HashOf(e Entry) string {
	e.Hash = ""
	body, _ := json.Marshal(e) // the struct has no unencodable field
	sum := sha256.Sum256(append([]byte(e.PrevHash+"\n"), body...))
	return hex.EncodeToString(sum[:])
}

// Seal fills Format, PrevHash and Hash for an entry appended after prev.
func Seal(e Entry, prevHash string) Entry {
	if e.Format == "" {
		e.Format = EntryFormat
	}
	e.PrevHash = prevHash
	e.Hash = HashOf(e)
	return e
}

// ChainBreak says where Verify stopped.
type ChainBreak struct {
	Index int    `json:"index"` // 0-based position in the list
	Seq   int    `json:"seq"`
	Why   string `json:"why"`
}

// Verify re-walks the chain and names the first entry that does not hold.
func Verify(entries []Entry) *ChainBreak {
	prev := ""
	for i, e := range entries {
		switch {
		case e.Format != EntryFormat:
			return &ChainBreak{i, e.Seq, fmt.Sprintf("unknown entry format %q", e.Format)}
		case e.Seq != i+1:
			return &ChainBreak{i, e.Seq, fmt.Sprintf("entry %d is numbered %d", i+1, e.Seq)}
		case e.PrevHash != prev:
			return &ChainBreak{i, e.Seq, "it does not point at the entry before it (an entry was removed, added or reordered)"}
		case HashOf(e) != e.Hash:
			return &ChainBreak{i, e.Seq, "its content no longer matches its hash (the entry was changed after it was written)"}
		}
		prev = e.Hash
	}
	return nil
}

// PhotoHash is the hex sha256 of photo bytes.
func PhotoHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
