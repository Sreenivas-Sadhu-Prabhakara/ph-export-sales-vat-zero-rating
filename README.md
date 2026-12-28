# PH Export-Sales VAT Zero-Rating Substantiation & Refund Pack

Part of **Open MSME**, free and open-source software for micro and small businesses in India and the Philippines.

## What it does

Philippine export sales of goods are VAT zero-rated, and the input VAT on them can be refunded under NIRC Sec. 112(A) — for the sales the exporter can prove. This tool:

1. keeps **one evidence bundle per export sale**: the sales invoice, the Bureau of Customs export declaration, the bill of lading or air waybill, and each bank credit of the inward foreign-currency remittance;
2. **reconciles** them: invoice ↔ declaration value (a difference must be entered with its reason and must equal the gap), invoice ↔ remittances received plus bank charges, invoice peso amount ↔ foreign amount × rate (±1 centavo), currencies, pesos-not-foreign-currency, the same invoice entered twice, the same purchase invoice entered twice (the claim is blocked until one is deleted), one declaration shared by several invoices, one bank credit spread across invoices beyond its total. References are matched with case, spaces and punctuation removed, and look-alikes are named;
3. works out the **input VAT attributable to zero-rated sales** for a taxable quarter, from the purchase invoices you enter, counting only the substantiated sales. Total sales, which split the common input VAT, use the zero-rated sales as declared on the quarterly VAT return, so an export sale left out of the bundles cannot shrink them; export sales entered above that figure block the claim;
4. lays out the **refund packet**: Schedule 1 (zero-rated sales and their evidence), Schedule 2 (purchases with input VAT), the computation line by line, and the documents for the DTI Export Marketing Bureau and the BIR by the checklist that applies to the period. Print it, or download either schedule as CSV.

## Who it's for

VAT-registered Philippine exporters of goods who accumulate input VAT, and the bookkeepers who prepare their claims.

## The named rules it implements

| Rule | Used for | Source | Checked |
|---|---|---|---|
| NIRC Sec. 106(A)(2)(a)(1): export sales at 0%, paid in acceptable foreign currency accounted for under BSP rules | a sale or remittance in PHP is flagged; one bundle per sale | https://lawphil.net/statutes/repacts/ra2005/ra_9337_2005.html | read 2026-12-29 |
| NIRC Sec. 112(A): claim "within two (2) years after the close of the taxable quarter when the sales were made"; input tax "to the extent that such input tax has not been applied against output tax"; common input tax "allocated proportionately on the basis of the volume of sales"; transitional input tax excluded | deadline = quarter end + 2 years (a quarter closing on 29 February ends on 28 February); output-VAT cap; allocation | https://lawphil.net/statutes/repacts/ra2005/ra_9337_2005.html (kept by RA 12066: https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html) | read 2026-12-29; law check 2026-12-22 |
| NIRC Sec. 112(C) as amended by RA 12066 (CREATE MORE): 90 days to decide from complete documents; 15 days to ask for reconsideration, 15 for the BIR to decide; 30 days to appeal to the CTA | shown with the claim | https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html | law check 2026-12-22 |
| RMC No. 37-2025 (10 April 2025): BIR Form No. 1914 "Application for VAT Credit/Refund Claims"; checklist Annex A.1.1 for taxable periods before 1 April 2025, A.1.2 from 1 April 2025; from then the DTI-EMB certifies export sales and its certification replaces BLs/AWBs and bank remittance proofs at the BIR; quarterly VAT return showing the deduction filed on or before the application; sworn certification Annex A.1.3.1/A.1.3.2; late claims recommended for outright denial | checklist choice, the two bundles, the draft stamps | https://bir-cdn.bir.gov.ph/BIR/pdf/RMC%20No.%2037-2025%20Digest.pdf | digest read 2026-12-29; **the annexes themselves were not read** |
| RA 11976 (Ease of Paying Taxes): the invoice, not an official receipt, supports a sale; taxpayer sizes micro < PHP 3M, small 3M–<20M, medium 20M–<1B, large ≥ 1B | a sale whose document is titled Official Receipt does not reconcile; taxpayer size on the packet | https://lawphil.net/statutes/repacts/ra2024/ra_11976_2024.html | law check 2026-12-22 |
| RMC 98-2026 / RMC 123-2026 (e-invoicing compulsory from 1 May 2027) | the packet states it is not a BIR e-invoice | https://www.reyestacandong.com/revenue-memorandum-circular-rmc-no-123-2026/ | law check 2026-12-22 |
| VAT rate 12% (NIRC Sec. 106(A)) | only to flag a purchase whose VAT is more than PHP 1 away from 12% of its net | https://lawphil.net/statutes/repacts/ra2005/ra_9337_2005.html | **not re-checked in this build: check current rules** |

All of these figures live in one file, `internal/zerorate/params.go`. Each one can be changed in **Rules & settings**, and the packet is stamped **DRAFT** until the operator confirms each figure against the current rule. Changing a figure withdraws its confirmation.

**This tool's own working methods** (labelled as such in the computation):

- Input VAT is scaled to the *substantiated* sales: direct input VAT × proved ÷ all zero-rated sales, and common input VAT × proved ÷ total sales. Input VAT for a sale that cannot be proved is treated as not refundable.
- Output VAT of the quarter is set against the quarter's creditable input VAT first, and the claim is capped at what is left. Excess input VAT carried over from earlier quarters is not counted.
- Every division rounds half up to the centavo, once. Foreign amounts are integer hundredths, rates integer millionths of a peso, conversions exact (big integers). No binary floats.

## Install and run

```sh
go build
./ph-export-sales-vat-zero-rating -addr 127.0.0.1:8080 -data ./claim-data.json
```

Open http://127.0.0.1:8080. Go 1.25+, standard library only. Tests: `go test ./...`.

**Your data.** Everything is in the one JSON file named by `-data`, written atomically with permissions 0600: readable by your user account (and by anyone with administrator access to the machine), nobody else. It holds buyer names, supplier TINs and bank references. The tool makes no network call; CSV file names carry only the quarter and the schedule, never a name or TIN. An empty or cut-off data file, or one that holds no claim file (`null`, `{}`, another program's file), is refused at start-up rather than opened as empty.

## Scope and accuracy — what it does NOT do

- It does not file anything and does not make a claim succeed. The packet's layout is **this tool's own working layout**: not BIR Form No. 1914, not the BIR's or DTI-EMB's prescribed schedule or template, and not a BIR invoice or e-invoice. Check the current prescribed forms and annexes before filing.
- The document lists in the bundles come from the RMC 37-2025 digest, not from the annex checklists, which were not read. Tick them against the current annex.
- Goods only. Not handled: zero-rated services under Sec. 108(B), effectively zero-rated sales, importations (BOC-RAD VAT payment certification), amortised input VAT on capital goods, transitional input tax, Sec. 112(B) claims on cessation, credit memos reducing an export sale, the 70% export threshold for zero-rated local purchases.
- Remittances are judged in the invoice currency; the forex gain or loss against the peso credit is reported, not judged.
- It checks only what is typed. It cannot tell that a document is genuine, that the BSP rules were followed, or that a bank credit really pays this sale.
- Bundles and purchases can be edited and deleted: this is a working file for assembling a claim, not a statutory register, and it keeps no history of changes.
- One file on one machine; no sync between devices.

MIT licence.
