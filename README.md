# BIS Hallmarking (HUID) Register for Small Jewelers

A per-piece hallmarking register for small gold jewellers in India. Log each article with its grade, weight and photo, group pieces into lots sent to an Assaying & Hallmarking Centre (AHC), and record the HUID or the failure that comes back. Each piece shows whether it is hallmarked, pending, old stock with a hallmark but no HUID, or exempt, and why. When a piece is sold, the tool writes the purity disclosure the bill must carry.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/): free, open-source software for micro and small businesses.

One Go binary, standard library only. It serves a small web interface on the loopback address and keeps everything in one JSON file on your machine. **It makes no outbound network call**: no BIS, no Manak Online, no telemetry.

## What it does

- **Pieces.** Tag, description, BIS grade, gross and net weight in whole milligrams, kind of article (ordinary, Kundan/Polki/Jadau, watch or pen, or another exemption in your own words), the hallmark already on it (none / old hallmark without HUID / HUID), an optional photo, and a note. Tags typed two ways (`B-101`, `b 101`) are refused as one tag.
- **AHC lots.** Pieces that are not hallmarked, carry an old hallmark, or failed before can be sent. The expected charge is `max(n × fee per article, minimum per consignment)`, before tax. The fee figures are copied into the lot when it is sent, so a later settings change cannot rewrite it. The AHC's actual charge is recorded on return and compared.
- **Returns.** Each piece comes back hallmarked with a HUID (six letters or digits, normalised to capitals) or not hallmarked with the AHC's reason. Partial returns are allowed, and the pieces still out are counted, with days out. A HUID already on a piece in stock is refused. HUIDs that look alike on a loupe (O/0, I/1, ...) are flagged.
- **May it be sold?** Every piece carries a verdict with the rules and your answers behind it: *hallmarked*, *not compulsory* (and each reason), *needs a HUID*, or *cannot say* until you answer the question it depends on. A failed piece may not be sold as its grade. A sale is refused unless the verdict allows it.
- **Disclosure at sale.** Net weight, carat and fineness, the hallmark and HUID, the hallmarking charge, and the BIS line on verifying purity at any recognised AHC, plus a pointer to "Verify HUID" in the BIS Care app. It is frozen into the sale entry and can be printed.
- **The trail.** Append-only: no edit, no delete. A correction is a new entry that names the original and gives a reason. It either replaces the original (pieces, returns) or voids it (any entry). Corrections apply at the original's position on replay, so a late correction gives the same result as a timely one. A correction that changes what an earlier bill said is named beside that bill. Entries are SHA-256 hash-chained under the tag `huid-entry-v1`, and photo hashes are in the chain. "Check the chain" re-reads the file on disk and names the entry where it breaks. While the chain is broken, nothing more is recorded.
- **CSV export** of the register as it now stands.

## Who it's for

Small goldsmiths, karigars and single-counter jewellers in districts under compulsory gold hallmarking, who send pieces to an AHC and need to know, piece by piece, what is hallmarked, what is out, what is old stock, and what may go across the counter.

## The named rules it implements

Every figure lives in one file, `internal/huid/rules.go`, with its source. Every figure the shop might need to change is also a setting, recorded on the trail.

| Rule | What the tool does | Source (read on) |
| --- | --- | --- |
| IS 1417 gold grades: 14K 585, 18K 750, 20K 833, 22K 916, 23K 958, 24K 995 | The only grades a piece can have. All compulsory in a covered district. | [BIS Hallmarking FAQ](https://www.bis.gov.in/hallmarking-overview/hallmarking-faqs/hallmarking-faq/?lang=en), 2026-12-29 |
| 9 carat (375) | Accepted as a grade. Whether it is compulsory is **your setting**, "not settled" by default, so a 9K piece reads *cannot say*. A 2025 report and a March 2026 BIS statement disagree. | Open MSME law check, 2026-12-22 |
| HUID: six alphanumeric characters | Shape check and uniqueness only. **No check digit exists in this tool**, and it is not verified with BIS. | BIS Hallmarking FAQ, 2026-12-29 |
| Compulsory districts: 398 districts in 26 States/UTs, Fourth Amendment Order, S.O. 5997(E), 2 November 2026 | **The district list is not shipped.** You record whether your district is covered and which order you checked. Until then, verdicts read *cannot say*. Changing the district clears the answer. | [SCC Online, 2026-11-14](https://scconline.com/blog/post/2026/11/14/gold-hallmarking-district-list-fourth-amendment-order-2026), checked 2026-12-22 |
| Exemptions: turnover up to Rs 40 lakh, articles under 2 g, Kundan/Polki/Jadau, gold watches and fountain pens, others BIS lists | Turnover and the 2 g limit are editable settings. Under 2 g is judged on **gross** weight, the stricter reading, because the text does not say gross or net. "Another exemption" is shown as **not checked**. | [BIS Hallmarking - Jewellers FAQ 9, 11](https://www.bis.gov.in/hallmarking-jewellers/?lang=en), 2026-12-29 |
| Old stock with the earlier hallmark must be re-hallmarked with a HUID before sale | Such pieces are their own status, never counted as hallmarked. | [BIS Hallmarking - Jewellers FAQ 23](https://www.bis.gov.in/hallmarking-jewellers/?lang=en), 2026-12-29 |
| Hallmarking fee, gold: Rs 75 per article, minimum Rs 200 per consignment, plus tax, from 2026-09-14 | Seeded, editable, with a notice when yours differ. Tax is **not** computed. | [SCC Online, 2026-09-18](https://www.scconline.com/blog/post/2026/09/18/bis-revises-hallmarking-fees-for-gold-and-silver-articles/), checked 2026-12-22 |
| Bill contents: description, net weight, purity in carat and fineness, hallmarking charges, and "the consumer can get the purity ... verified from any of the BIS recognized AHC" | Written into every sale's disclosure. | [BIS Guidelines for Jewellers, HM/Jeweller/Guideline/2, July 2026, cl. 7.3](https://www.bis.gov.in/wp-content/uploads/2026/07/Guidelines-for-Jewellers.pdf), 2026-12-29 |
| HUID on the invoice is voluntary; HUID records are not required | The tool does not call either compulsory. This register is the shop's own record. | BIS Jewellers FAQ 47, 48, 2026-12-29 |

## Install and run

```sh
go build .
./bis-hallmarking-huid-register-small -addr 127.0.0.1:8080 -data ./bis-hallmarking-huid-register-small-data.json
```

Open `http://127.0.0.1:8080`. Go 1.25 or later. Tests: `gofmt -l . && go vet ./... && go test ./...`.

The data file is written with mode 0600, so only your user account (and an administrator of the machine) can read it. It holds tags, weights, HUIDs, bill numbers and photos. It holds no customer names. An empty, cut-off or foreign file is refused at start-up, never opened as an empty register. Writes go to a temporary file that is renamed over the old one.

## Scope and accuracy

- **Gold only.** Silver (voluntary hallmarking; HUID on hallmarked silver from 1 September 2025 was seen only in search results) is not covered.
- **Not a compliance check.** A verdict applies the rules above to your answers. It never says you are compliant, and an exemption you state is not checked.
- **Not connected to anything.** It does not file with Manak Online, update a HUID's status there, or verify a HUID. Use the BIS Care app for that.
- **Not a bill.** No GST, no making charge, no invoice numbering: see the [Jewellery Stock, HUID & Making-Charge Biller](https://sreenivas-sadhu-prabhakara.github.io/jewellery-stock-huid-making-charge/). For karigar issue and return by weight, see the [Precious-Material Issue-&-Return Weight Ledger](https://sreenivas-sadhu-prabhakara.github.io/precious-material-issue-return-weight/).
- **Weights** are whole milligrams. A typed weight with a comma, or more than three decimal places, is refused rather than guessed. **Money** is whole paise. The per-piece charge offered at sale is what the AHC charged so far divided by the pieces back so far (a partial return is never spread over pieces still at the AHC), rounded half-up to the paisa, and you can change it.
- The hash chain shows that the file was changed after it was written. It does not stop someone with the file from rewriting the whole chain from scratch.
- One machine, one browser. There is no sync between devices.

MIT licensed.
