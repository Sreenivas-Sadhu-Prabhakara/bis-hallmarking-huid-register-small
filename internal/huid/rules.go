package huid

// rules.go is the ONE place this tool keeps a statutory figure, a grade or a
// rule text. Each carries the source it was read from and the date it was
// read. Every figure the shop may need to change (fees, thresholds, whether
// its district is covered) is also a setting, seeded from here, so a change
// in the rules is a settings change and not a code change.

// Grade is one gold caratage BIS hallmarks under IS 1417.
type Grade struct {
	Code     string `json:"code"`     // "22K"
	Carat    int    `json:"carat"`    // 22
	Fineness int    `json:"fineness"` // parts per thousand: 916
	// Compulsory says whether hallmarking is compulsory for this grade in a
	// covered district. "setting" means the shop decides (the 9 carat grade,
	// whose status sources disagree).
	Compulsory string `json:"compulsory"` // "yes" | "setting"
	Source     string `json:"source"`
}

const (
	SrcGrades   = "BIS Hallmarking FAQ (IS 1417:2016, six caratages), https://www.bis.gov.in/hallmarking-overview/hallmarking-faqs/hallmarking-faq/?lang=en, read 2026-12-29"
	SrcNine     = "9 carat: a March 2026 BIS statement calls it a voluntary grade; a 2025 report calls it mandatory. Not settled, so you set it (Settings)."
	SrcJewel    = "BIS, Hallmarking - Jewellers FAQ (exemptions, FAQ 9 and 11; bill contents FAQ 19; HUID on invoice voluntary FAQ 47; HUID records not required FAQ 48), https://www.bis.gov.in/hallmarking-jewellers/?lang=en, read 2026-12-29"
	SrcGuide    = "BIS Guidelines for Jewellers, Doc HM/Jeweller/Guideline/2, July 2026, clause 7.3, https://www.bis.gov.in/wp-content/uploads/2026/07/Guidelines-for-Jewellers.pdf, read 2026-12-29"
	SrcFees     = "BIS revised hallmarking fees from 2026-09-14: gold Rs 75 per article, minimum Rs 200 per consignment, plus tax, https://www.scconline.com/blog/post/2026/09/18/bis-revises-hallmarking-fees-for-gold-and-silver-articles/, checked 2026-12-22"
	SrcDistrict = "Compulsory gold hallmarking covers 398 districts in 26 States and UTs under the Fourth Amendment Order, S.O. 5997(E), 2 November 2026, https://scconline.com/blog/post/2026/11/14/gold-hallmarking-district-list-fourth-amendment-order-2026, checked 2026-12-22. This tool does not carry the district list: check your own district against the order."
	SrcOldStock = "Old stock carrying the earlier hallmark without a HUID must be re-hallmarked with a HUID before sale: BIS, Hallmarking - Jewellers FAQ 23 (amendment orders of 3 and 31 March 2023), https://www.bis.gov.in/hallmarking-jewellers/?lang=en, read 2026-12-29"
)

// Grades are the BIS gold grades, highest first.
var Grades = []Grade{
	{"24K", 24, 995, "yes", SrcGrades},
	{"23K", 23, 958, "yes", SrcGrades},
	{"22K", 22, 916, "yes", SrcGrades},
	{"20K", 20, 833, "yes", SrcGrades},
	{"18K", 18, 750, "yes", SrcGrades},
	{"14K", 14, 585, "yes", SrcGrades},
	{"9K", 9, 375, "setting", SrcNine},
}

// GradeByCode finds a grade, or false.
func GradeByCode(code string) (Grade, bool) {
	for _, g := range Grades {
		if g.Code == code {
			return g, true
		}
	}
	return Grade{}, false
}

// Seeded figures (see the sources above).
const (
	SeedFeePerArticlePaise int64 = 75_00
	SeedFeeMinimumPaise    int64 = 200_00
	SeedTurnoverLimitPaise int64 = 40_00_000_00 // Rs 40 lakh
	SeedWeightLimitMg      int64 = 2_000        // under 2 grams is exempt
	SeedDistrictOrder            = "S.O. 5997(E), 2 November 2026 (398 districts)"
)

// Article types. Only "none" leaves the piece under compulsory hallmarking;
// the rest are exemptions BIS lists (SrcJewel). "other" is any other listed
// exemption, in the shop's own words, which this tool does not check.
const (
	TypeNone   = "none"
	TypeKundan = "kundan-polki-jadau"
	TypeWatch  = "watch-pen"
	TypeOther  = "other"
)

// ArticleTypeLabel is how a type reads in a verdict.
func ArticleTypeLabel(t string) string {
	switch t {
	case TypeKundan:
		return "Kundan, Polki or Jadau jewellery"
	case TypeWatch:
		return "a gold watch or fountain pen"
	case TypeOther:
		return "another exemption you stated"
	}
	return "ordinary jewellery or artefact"
}

// The lines the bill must carry for a hallmarked article (SrcGuide, 7.3).
const (
	VerifyLine   = "The consumer can get the purity of the hallmarked jewellery/artefacts verified from any of the BIS recognized Assaying & Hallmarking Centres."
	VerifyApp    = "The HUID can be checked with the 'Verify HUID' feature of the BIS Care app."
	HUIDBillNote = "Showing the HUID on the bill is voluntary (BIS Jewellers FAQ 47)."
)
