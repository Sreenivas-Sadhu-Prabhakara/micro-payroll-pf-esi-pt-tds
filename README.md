# Micro Payroll — PF, ESI, PT and TDS in one binary

Statutory Indian payroll for a shop with a handful of staff. It computes provident fund, pension and
deposit-linked insurance; state insurance; the state's professional tax; and tax deducted at source from
salary — and produces payslips with the working, the provident fund return file, and the
figure to remit to each office.

Part of [**Open MSME**](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for
micro and small businesses. Explainer:
<https://sreenivas-sadhu-prabhakara.github.io/micro-payroll-pf-esi-pt-tds/>

> **Every rate, wage ceiling, threshold and slab in this tool is a parameter in a config file you own and
> edit. Only three things are fixed in the programme: the one-half test in the definition of wages, the 26 days
> that turn monthly pay into a daily wage, and the dates on which one law replaced another. Verify every one against the current circular for the
> month you are paying.** The figures shipped are the ones the tool was written against, each labelled with
> the instrument it came from. Rates move, ceilings are renotified, and the Finance Act rewrites the slabs
> every year. The only correct figure is the one in force for the month you are paying.

## What it does

**One month at a time, for everybody on the register.** You put in the pay structure once — basic, dearness
allowance, retaining allowance, house rent allowance, other allowances — and each month only what changed:
days of unpaid absence, a bonus, arrears, overtime, a loan instalment. The tool does the rest.

**It works out wages the way the Code on Social Security does.** Provident fund and state insurance share one
definition: all pay, less house rent allowance, conveyance, overtime, commission and the other listed items,
with whatever part of those is above half of all pay added back. The tool tests it each month, which is why the
pay structure is not one number. Months to November 2025 keep the older rules, with a separate figure for each
scheme.

**It picks the rules by the month.** The provident fund ceiling is ₹15,000 to 16 September 2026 and ₹25,000
from the 17th, and September 2026 is worked out in two parts. Salary tax is under section 192 and Form 24Q to
March 2026, and section 392 and Form 138 from April.

**It knows the ceilings work in opposite directions.** The provident fund wage ceiling *caps the
contribution*: an employee whose wages are above it contributes on the ceiling unless they have agreed otherwise. The
state insurance wage limit *decides coverage and does not cap anything*: an employee under the limit
contributes on all their wages, and an employee whose wages cross the limit in the middle of a contribution
period goes on contributing to the end of that period. Getting these the same way round is the classic mistake, and it is the one
this tool is built around.

**It deducts tax the way the Income-tax Act says to, not the way a calculator does.** The month's deduction is a
slice of a projection of the whole tax year — gross salary to date, this month, the months that remain,
plus the previous employer's figures if the employee furnished them — revised every month. A rise in October
moves the projection for the whole year and the catch-up is spread over the months that are left. The
payslip shows the slab-by-slab working, the rebate, the cess and the division.

**It freezes a posted month.** The payslips in a posted month are the ones that were issued and the
contributions in it are the ones that were remitted, so a rate you change in October does not quietly rewrite
what was paid in June. Months post in order, because every year-to-date figure — the tax projection, the
professional tax ceiling, the insurance contribution period — is a running total of the months before it.

**It produces the files.** The Electronic Challan-cum-Return input for the provident fund, one line per
contributing member; a payroll sheet as CSV with the working as columns; and the remittance figures grouped
by the office they go to, with the heads each is made under.

## Who it's for

Micro-firms in India with under twenty employees, where the person who runs the payroll also runs the shop,
and where payroll software costs more than the payroll. A tailoring unit, a clinic, a small workshop, a
restaurant, a two-branch retailer, a coaching class. The tool holds a few hundred employees at most: it is
not a payroll bureau.

## The named rules it implements

Every citation below is to a named instrument. Where this tool is not confident of a current figure it
**does not state one** — it asks you for it.

| What | The named rule | What this tool does | Source |
|---|---|---|---|
| Wages, for the provident fund and state insurance | **Code on Social Security, 2020, section 2(88)**, in force 21 November 2025: all pay less a list of excluded items, with the part of those above one half of all pay added back | For December 2025 on, one wage figure for both, tested each month. To November 2025, the fund on basic, dearness and retaining allowance and insurance on the whole pay | [Code](https://prsindia.org/files/bills_acts/bills_parliament/2020/Code%20On%20Social%20Security,%202020.pdf), [in force](https://www.cyrilshroff.com/wp-content/uploads/2026/05/Client-Alert-Labour-Codes-Implementation-of-Rules.pdf) |
| Provident fund wage ceiling | **S.O. 5109(E), 17 September 2026**: ₹25,000 from 17 September 2026, ₹15,000 to 16 September 2026, for the fund, pension and insurance alike | Picks the ceiling by the day. September 2026 is worked out as 16 days on the old ceiling and 14 on the new, as in EPFO's own example | [EPFO FAQ, Q5, Q7, Q9](https://www.staffnews.in/wp-content/uploads/2026/10/EPFO_Wage_Ceiling_FAQs.pdf) |
| Who must be a member | From **17 September 2026**, staff on wages up to ₹25,000 | Names staff on ₹15,001 to ₹25,000 who are not in the fund, or not in the pension scheme, and takes the date they came in | [EPFO FAQ, Q9, Q29](https://www.staffnews.in/wp-content/uploads/2026/10/EPFO_Wage_Ceiling_FAQs.pdf) |
| Provident fund contribution | **Code on Social Security, 2020, Chapter III**, and the **Employees' Provident Funds Scheme, 2026**, from 29 June 2026; the Act and Scheme of 1952 before | Applies your employee and employer rates to the fund wage, capped at the ceiling unless the employee contributes on the whole wage. Twelve per cent applies to most establishments and ten to the notified classes, so both rates are parameters | [Schemes of 2026](https://assets.kpmg.com/content/dam/kpmgsites/in/pdf/2026/07/KPMG-Flash-News-New-Social-Security-Schemes-2026.pdf) |
| The split of the employer's share | **Employees' Pension Scheme, 2026**; the 1995 Scheme before 29 June 2026 | Takes the pension share out of the employer's contribution on the pension wage, with its own ceiling, and credits the rest to the fund — the "difference" column of the return | [Schemes of 2026](https://assets.kpmg.com/content/dam/kpmgsites/in/pdf/2026/07/KPMG-Flash-News-New-Social-Security-Schemes-2026.pdf) |
| Deposit-linked insurance | **Employees' Deposit Linked Insurance Scheme, 2026**; the 1976 Scheme before 29 June 2026 | Employer contribution at your rate on the insurance wage, with its own ceiling | [Schemes of 2026](https://assets.kpmg.com/content/dam/kpmgsites/in/pdf/2026/07/KPMG-Flash-News-New-Social-Security-Schemes-2026.pdf) |
| Administrative charges | 0.5 per cent of fund wages, at least ₹500 a month; **₹75 a month with no contributing member** | Your rate on the establishment's total fund wages with your monthly minimum, or the fixed charge when there is a provident fund code and nobody contributed | [EPFO FAQ, Q13](https://www.staffnews.in/wp-content/uploads/2026/10/EPFO_Wage_Ceiling_FAQs.pdf) |
| State insurance rates | **Social Security (Central) Rules, 2026, rule 19**: 0.75 and 3.25 per cent, as under the 1950 Rules | Applies your employee and employer rates to the month's wages | [Rules](https://prsindia.org/files/bills_acts/bills_parliament/2026/Social_Security_%28Central%29_Rules_2026.pdf) |
| Who is covered | **S.O. 6339(E)**, from 21 November 2026: ₹21,000, and ₹25,000 for an employee with a disability, as under the 1950 Rules | Coverage decided on the wages of an ordinary full month: overtime, bonus and arrears do not end it, and unpaid days or a late start do not bring anybody under the limit. The limit does not cap the contribution. That is this tool's reading of a limit set "a month" and of section 2(88), which counts what would be payable if the terms were fulfilled; no official example of a part month was found | [Limit](https://teamleaseregtech.com/updates/article/61528/mole-issued-revision-of-esi-wage-ceiling/) |
| Coverage through a contribution period | Contribution periods 1 April–30 September and 1 October–31 March, unchanged under the Code | An employee covered earlier in the period who crosses the limit goes on contributing to the end of it | [Periods](https://calcguru.in/esi-contribution-period-wage-ceiling-crossed/) (secondary source) |
| The lowest-paid pay nothing | An average daily wage of ₹176 or less, as under rule 52 of the 1950 Rules. For monthly pay it is a full month's wages divided by 26: **Social Security (Central) Rules, 2026, rule 2(1)(h)** | Exempts the employee's own share at or below your figure, which is ₹4,576 a month; the employer's share is still payable in full | [Rules](https://prsindia.org/files/bills_acts/bills_parliament/2026/Social_Security_%28Central%29_Rules_2026.pdf) |
| Professional tax — the power to levy | **Article 276 of the Constitution of India** | The levy is a state's own; the tool applies the schedule you enter | — |
| Professional tax — the ceiling | **Article 276(2)**: two thousand five hundred rupees per person per year | Holds the year's total to your ceiling and says on the payslip when it has bitten | — |

Salary tax is under the **Income-tax Act, 1961** for months to March 2026 and the **Income-tax Act, 2025** from
April 2026. The tool shows the number that goes with the month, and takes a month's salary as paid in that month.

| What | To March 2026 (1961 Act) | From April 2026 (2025 Act) | What this tool does | Source |
|---|---|---|---|---|
| Tax deducted from salary | 192(1) | **392(1)** | Projects the year, computes the tax, credits what has been deducted, divides by the months that remain | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf), [from 1 April 2026](https://www.incometax.gov.in/iec/foportal/help/all-topics/e-filing-services/tds-compliance) |
| Standard deduction | 16(ia) | **19(1)**, Table, Sl. No. 2 | Your figure for the regime, limited to the salary | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| Professional tax as a deduction | 16(iii) | **19(1)**, Table, Sl. No. 1 | Deducted where the regime allows it; the new regime does not, and the payslip says so | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| Other income or a housing loss | 192(2B); Form 12BB, rule 26C | **392(4)**; **Form 122**, rule 204 | Taken into the estimate. Other income can only increase the deduction; a loss from house property is the one thing that reduces it, up to ₹2,00,000 (section 71(3A), now **109(1)(b)**) | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf), [Form 122](https://www.incometaxindia.gov.in/documents/d/guest/form-122-faqs) |
| Savings and other claims | 80C, 80CCD, 80D; Form 12BB | **123, 124, 126**; **Form 124**, rule 205 | Deducted up to your limits where the regime allows it | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf), [Form 124](https://themunim.com/blog/form-124-under-income-tax/) |
| A previous employer in the same year | 192(2) | **392(4)**; Form 122 | Their salary and the tax they deducted are taken in, so the slabs are not applied twice from the bottom | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| Rebate | 87A | **156** | Your rebate and ceiling for the regime, with marginal relief where the regime's rebate carries one | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| Rounding | 288A, 288B | **516** | Total income and the tax payable are rounded to the nearest ten rupees | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| No permanent account number | 206AA | **397(2)** | Warns that a higher rate is required and that this tool has **not** applied one | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| The deductor's account number | 203A | **397(1)** | Warns if tax is being deducted with no TAN on the establishment | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf) |
| Quarterly statement and certificate | Form 24Q, rule 31A; Form 16 | **Form 138**; **Form 130** | Names the form and the quarter each month's deduction belongs to on the remittance sheet | [Forms](https://bcasonline.org/wp-content/uploads/2026/04/Convergence-Divergence-Provisions-Procedures-of-TDS-and-TCS-Changes-in-Income-Tax-Act-2025-vs-Income-Tax-Act-1961.pdf), [Form 138](https://taxgst.in/new-tds-return-forms-138-140/) |
| The new regime | 115BAC | **202(1)** | Shipped as a year-stamped entry in the config file, with its own allowed deductions. The slabs for tax year 2026-27 are those of FY 2025-26, in both regimes | [Act](https://egazette.gov.in/WriteReadData/2025/265620.pdf), [no change for 2026-27](https://www.businesstoday.in/personal-finance/tax/story/income-tax-slabs-fy-2026-27-will-rates-change-from-april-1-under-new-tax-rules-details-523303-2026-04-01) (secondary source) |

### If you used this tool before December 2026

The first version held the provident fund ceiling at ₹15,000 for every month, charged insurance on the whole of
the pay, and charged nothing in a month with no contributing member.

- **Your rate file is not changed for you.** The tool shows which saved figures are out of date and since when.
  **Take the current figures** puts those right and leaves your other figures alone.
- **Months you have posted keep every figure.** The tool names the months and the staff that were worked out on
  replaced rules. Ask your provident fund and ESIC offices how to put a remitted month right.
- **Fill in how much of each person's other allowances counts as wages.** A special allowance does; conveyance
  does not. Until you say, none of it is counted and each run reminds you.
- **November 2025** is run on the old rules as a whole, although the new definition began on the 21st.
- **Look at months with unpaid days or a late start.** The first version held the ₹21,000 insurance limit against
  the part month's pay, so somebody above the limit could be charged, and then kept in cover to the end of the
  period. It also divided by the days in the month instead of 26, so somebody on ₹4,577 to ₹5,456 a month, or a new
  joiner's first few days, could be let off the employee's share. The tool does not list these months for you.

### What is deliberately **not** in this tool

- **No state's professional tax schedule.** Professional tax is levied state by state under each state's own
  Act. The bands, the amounts, the month some states load and whether the state levies it at all are in that
  Act, and there is no national table to ship. The two schedules in the config file are labelled `EXAMPLE`,
  their `source` says `EXAMPLE ONLY — not a citation`, and **none is selected out of the box**: professional
  tax is nought, with the payslip saying why, until you put your own state's notified schedule in.
- **No surcharge schedule.** The surcharge rates differ between the regimes and the Finance Act revises
  them. The config ships none. If an employee's total income goes above the warning threshold you have set,
  the payslip carries a warning saying the figure is short by the surcharge and telling you to enter the
  schedule — rather than quietly producing a number that is wrong.
- **No due dates and no late-payment interest or damages.** Each scheme sets its own, they change, and a
  wrong due date is worse than none. The remittance sheet gives the amounts and says to check the dates.
- **No fee, no penalty, no portal.** The tool submits nothing, contacts nothing, and knows nothing you did
  not type in.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o micro-payroll-pf-esi-pt-tds .
./micro-payroll-pf-esi-pt-tds

# or run it straight from the source directory
go run .

# choose a different port, payroll file or rate file
./micro-payroll-pf-esi-pt-tds -addr 127.0.0.1:8137 \
    -data ~/payroll/nandi-tailors.json -config ~/payroll/rates-2026-27.json

# run the tests
go test ./...
```

Then open `http://127.0.0.1:8080/`. It binds to the loopback address, so it is not reachable from your
network unless you deliberately change `-addr`.

**Start with the rate file.** It is written with the shipped figures the first time you run the tool. Open
it — in the tool under *Rates & thresholds*, or in any text editor — and check every figure against the
circular in force. Then put your state's professional tax schedule in and select it, set the establishment's
codes, and add your staff.

Rates in the file are in **basis points** — hundredths of a per cent, so twelve per cent is `1200` and 0.75
per cent is `75` — and amounts are in **paise**, so fifteen thousand rupees is `1500000`. Both are integers
on purpose: every statutory rate in Indian payroll falls on a hundredth of a per cent or coarser, and money
that is added up twelve times and then divided by twelve has to come back to where it started. There is no
binary float anywhere in the arithmetic.

## Scope and accuracy — what it does **not** do

- **It is not advice and it is not a filing service.** It submits nothing, it is connected to no portal, and
  it holds no deadline. Confirm every rate, ceiling, slab and date with the office concerned — the regional
  provident fund office, the ESIC branch, your state's professional tax authority, your assessing officer or
  your chartered accountant — before you pay or remit.
- **It knows only what you typed in.** An employee you did not add cannot appear; a wage typed wrongly stays
  wrong; a declaration is a declaration and is verified by nobody.
- **No surcharge and no marginal relief on surcharge unless you enter the schedule.** With the shipped,
  empty schedule a high earner's tax is short by the surcharge, and the payslip says so.
- **No higher rate for a missing PAN.** Section 397(2), once 206AA, requires one; this tool warns and does not apply it.
- **Nothing for a resident of sixty or more.** The higher exemption limit is not shipped. Copy the regime in
  the config file, change the first slab and point the employee at the copy.
- **No perquisites, no valuation, no house-rent exemption.** The tool takes the pay
  components you give it as salary. If an employee has a perquisite or claims a rent exemption, that
  computation is not here.
- **No gratuity, no bonus under the Code on Wages, 2019, no leave encashment, no final settlement.** A
  bonus you pay is an amount you type in; the tool does not work out whether one is due.
- **The one-half test uses the pay you type in.** It leaves out reimbursements and the employer's own provident
  fund contribution, which are on the Code's list of excluded items. Ask your adviser if either is large.
- **No check on the employer's pension contribution.** Section 124 allows it up to 14 per cent of salary in the new
  regime and 10 per cent in the old one. The payslip says so; the tool deducts what you enter.
- **The employer's insurance share for a person with a disability is shown in full.** Rule 19(2) of the Social
  Security (Central) Rules, 2026 lets the Central Government bear it for up to three years. Ask your ESIC office.
- **It does not know anybody's age.** Pension contributions stop at 58: take the employee out of the pension
  scheme yourself when they reach it.
- **No labour welfare fund, no state-specific levy beyond professional tax.**
- **Pay is pro-rated over calendar days.** If your establishment pro-rates over working days, enter the
  equivalent number of calendar days; the payslip states the convention it used.
- **The return file layout is not guaranteed.** The provident fund portal is the authority on its own file
  format and has changed it before. Check the layout against the portal's current specification before you
  upload.
- **It is not multi-establishment.** One register, one establishment, one set of codes.

## What it stores

Two plain JSON files, at the paths given by `-data` and `-config`, printed when the tool starts and shown in
the interface. One holds your staff, their pay and the months you have posted; the other holds the rates.
Both are written with owner-only permissions and written atomically — to a temporary file in the same
directory, then renamed into place — so an interrupted write cannot corrupt what you already had. Back them
up by copying those two files.

Nothing else leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it
makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update check, no
third-party script or font, and no connection to any government system.

## Licence

MIT. See [LICENSE](LICENSE).
