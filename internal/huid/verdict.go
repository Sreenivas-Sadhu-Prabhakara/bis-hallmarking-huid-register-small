package huid

import (
	"fmt"
	"strings"
)

// Statuses a piece can be in, derived by replaying the register.
const (
	StPending    = "pending"    // never hallmarked, not sent
	StLegacy     = "legacy"     // old hallmark without a HUID
	StAtAHC      = "at-ahc"     // sent, not back
	StHallmarked = "hallmarked" // carries a HUID recorded here
	StFailed     = "failed"     // came back from the AHC not hallmarked
	StSold       = "sold"
)

// Verdict codes.
const (
	VHallmarked    = "hallmarked"     // may be sold as hallmarked
	VNotRequired   = "not-required"   // exempt or outside compulsory hallmarking
	VNeedsHallmark = "needs-hallmark" // compulsory and not hallmarked
	VCannotSay     = "cannot-say"     // a setting the answer depends on is unanswered
	VAway          = "at-ahc"
	VFailed        = "failed"
	VSold          = "sold"
)

// Verdict is the answer to "may this piece be sold, as far as hallmarking
// goes?" It always carries the rules it came from. It never says the shop is
// compliant: only that the rules loaded here, applied to the shop's own
// answers, give this result.
type Verdict struct {
	Code    string   `json:"code"`
	MaySell bool     `json:"maySell"`
	Summary string   `json:"summary"`
	Reasons []string `json:"reasons"`
	Missing []string `json:"missing,omitempty"` // settings to answer before this can be decided
	Sources []string `json:"sources"`
}

// Judge decides the verdict for a piece in a status under the settings.
func Judge(p Piece, status, huid string, s Settings) Verdict {
	g, gradeKnown := GradeByCode(p.Grade)
	switch status {
	case StSold:
		return Verdict{Code: VSold, Summary: "Sold.", Sources: []string{}}
	case StAtAHC:
		return Verdict{Code: VAway, Summary: "At the hallmarking centre: not in the shop to sell.", Sources: []string{}}
	case StFailed:
		return Verdict{Code: VFailed, Summary: fmt.Sprintf("Came back from the AHC without a hallmark. Do not sell it as %s: it did not pass as that grade.", p.Grade),
			Reasons: []string{"An article the AHC would not hallmark at its declared grade cannot be represented as that grade."}, Sources: []string{SrcGuide}}
	case StHallmarked:
		return Verdict{Code: VHallmarked, MaySell: true,
			Summary: fmt.Sprintf("Hallmarked, HUID %s as recorded here. This tool has not checked it with BIS: the customer can, in the BIS Care app.", huid),
			Sources: []string{SrcGrades}}
	}

	var reasons, missing []string
	sources := []string{}
	switch s.DistrictCovered {
	case "no":
		reasons = append(reasons, fmt.Sprintf("You recorded that %s is not a district under compulsory hallmarking (order checked: %s). The exemptions and the duty apply only in notified districts.", orName(s.District), orName(s.DistrictOrder)))
		sources = append(sources, SrcDistrict)
	case "yes":
	default:
		missing = append(missing, "whether your district is under compulsory hallmarking (Settings)")
	}
	if s.TurnoverPaise == nil {
		missing = append(missing, "last year's turnover, for the turnover exemption (Settings)")
	} else if *s.TurnoverPaise <= s.TurnoverLimitPaise {
		reasons = append(reasons, fmt.Sprintf("Turnover exemption: you recorded annual turnover of %s, which is not more than %s.", Rupees(*s.TurnoverPaise), Rupees(s.TurnoverLimitPaise)))
		sources = append(sources, SrcJewel)
	}
	// Judged on GROSS weight, the stricter reading: the BIS text says
	// "articles under 2 grams" without saying gross or net.
	if p.GrossMg < s.WeightLimitMg {
		reasons = append(reasons, fmt.Sprintf("Weight exemption: gross weight %s is under %s (judged on gross weight, the stricter reading).", Grams(p.GrossMg), Grams(s.WeightLimitMg)))
		sources = append(sources, SrcJewel)
	}
	switch p.ArticleType {
	case TypeKundan, TypeWatch:
		reasons = append(reasons, fmt.Sprintf("Article exemption: you recorded it as %s.", ArticleTypeLabel(p.ArticleType)))
		sources = append(sources, SrcJewel)
	case TypeOther:
		reasons = append(reasons, fmt.Sprintf("Exemption as you stated it: %q. This tool has not checked that this exemption exists or applies.", p.Exemption))
		sources = append(sources, SrcJewel)
	}
	if !gradeKnown {
		missing = append(missing, fmt.Sprintf("grade %q is not a BIS grade this tool knows", p.Grade))
	} else if g.Compulsory == "setting" {
		switch s.NineCarat {
		case "no":
			reasons = append(reasons, "You set 9 carat as a voluntary grade.")
			sources = append(sources, SrcNine)
		case "yes":
		default:
			missing = append(missing, "whether 9 carat is compulsory (Settings; sources disagree)")
		}
	}

	if len(reasons) > 0 {
		return Verdict{Code: VNotRequired, MaySell: true,
			Summary: "Hallmarking is not compulsory for this piece on the rules and answers below. This tool does not make you compliant: check the rule that applies.",
			Reasons: reasons, Missing: missing, Sources: sources}
	}
	if len(missing) > 0 {
		return Verdict{Code: VCannotSay,
			Summary: "Cannot say whether this may be sold unhallmarked until you answer: " + strings.Join(missing, "; ") + ". Until then, treat it as needing a HUID.",
			Missing: missing, Sources: []string{SrcJewel}}
	}
	why := []string{fmt.Sprintf("%s gold in a district you recorded as covered, %s gross, not an exempt article, turnover above the exemption.", p.Grade, Grams(p.GrossMg))}
	sources = []string{SrcJewel, SrcGrades}
	if status == StLegacy {
		why = append(why, "It carries an older hallmark without a HUID: it must be re-hallmarked with a HUID before sale.")
		sources = append(sources, SrcOldStock)
	}
	return Verdict{Code: VNeedsHallmark,
		Summary: "Needs a HUID hallmark before it is sold. Send it to an AHC.",
		Reasons: why, Sources: sources}
}

func orName(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(not written down)"
	}
	return s
}

// LotFee is the hallmarking charge BIS fixes for a gold consignment of n
// articles: per article, but never under the minimum. Excludes tax.
func LotFee(n int, perArticle, minimum int64) int64 {
	if n <= 0 {
		return 0
	}
	fee := int64(n) * perArticle
	if fee < minimum {
		return minimum
	}
	return fee
}

// Disclosure is the text the bill must carry for this piece, as the tool
// writes it at the moment of sale. It is the shop's text to copy onto its own
// bill; this tool does not issue invoices.
func Disclosure(p Piece, status, huid string, chargePaise int64, v Verdict) string {
	g, _ := GradeByCode(p.Grade)
	var b strings.Builder
	fmt.Fprintf(&b, "Article: %s [tag %s]\n", p.Description, p.Tag)
	fmt.Fprintf(&b, "Net weight of gold: %s (gross %s)\n", Grams(p.NetMg), Grams(p.GrossMg))
	fmt.Fprintf(&b, "Purity: %d carat, fineness %d\n", g.Carat, g.Fineness)
	if status == StHallmarked {
		fmt.Fprintf(&b, "Hallmark: BIS mark, %s%d, HUID %s\n", p.Grade, g.Fineness, huid)
		fmt.Fprintf(&b, "Hallmarking charges: %s\n", Rupees(chargePaise))
		b.WriteString(VerifyLine + "\n")
		b.WriteString(VerifyApp + "\n")
	} else {
		b.WriteString("Not hallmarked. Sold under:\n")
		for _, r := range v.Reasons {
			b.WriteString("  - " + r + "\n")
		}
	}
	return b.String()
}
