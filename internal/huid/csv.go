package huid

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// WriteCSV writes one row per piece as the register now has it. Weights are
// grams to three places, exactly as stored in milligrams.
func WriteCSV(w io.Writer, st *State) error {
	cw := csv.NewWriter(w)
	head := []string{"piece", "tag", "description", "grade", "fineness", "gross_g", "net_g", "article_type", "exemption",
		"origin", "status", "huid", "lot", "sent_on", "returned_on", "failed_reason", "sold_on", "bill", "hallmarking_charge_rs",
		"verdict", "verdict_summary", "corrected"}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, p := range st.Pieces {
		g, _ := GradeByCode(p.Piece.Grade)
		soldOn, bill, charge := "", "", ""
		if p.Sale != nil {
			soldOn, bill = p.Sale.SoldOn, p.Sale.Bill
			charge = strings.TrimPrefix(Rupees(p.Sale.ChargePaise), "Rs ")
		}
		lot := ""
		if p.Lot != 0 {
			lot = strconv.Itoa(p.Lot)
		}
		row := []string{strconv.Itoa(p.ID), p.Piece.Tag, p.Piece.Description, p.Piece.Grade, strconv.Itoa(g.Fineness),
			strings.TrimSuffix(Grams(p.Piece.GrossMg), " g"), strings.TrimSuffix(Grams(p.Piece.NetMg), " g"),
			p.Piece.ArticleType, p.Piece.Exemption, p.Piece.Origin, p.Status, p.HUID, lot, p.SentOn, p.ReturnedOn, p.FailReason,
			soldOn, bill, charge, p.Verdict.Code, p.Verdict.Summary, strconv.FormatBool(p.Corrected)}
		for i, c := range row {
			row[i] = safeCell(c)
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// safeCell stops a spreadsheet reading a typed cell as a formula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
