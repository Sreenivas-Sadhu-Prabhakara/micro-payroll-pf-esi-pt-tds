# Micro Payroll — PF, ESI, PT and TDS in one binary

Statutory Indian payroll for a shop with a handful of staff. It computes provident fund, pension and
deposit-linked insurance; state insurance; the state's professional tax; and tax deducted at source from
salary under section 192 — and produces payslips with the working, the provident fund return file, and the
figure to remit to each office.

Part of [**Open MSME**](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free, open-source tools for
micro and small businesses. Explainer:
<https://sreenivas-sadhu-prabhakara.github.io/micro-payroll-pf-esi-pt-tds/>

> **Every rate, wage ceiling, threshold and slab in this tool is a parameter in a config file you own and
> edit. Not one of them is a constant in the programme. Verify every one against the current circular for the
> month you are paying.** The figures shipped are the ones the tool was written against, each labelled with
> the instrument it came from. Rates move, ceilings are renotified, and the Finance Act rewrites the slabs
> every year. The only correct figure is the one in force for the month you are paying.

## What it does

**One month at a time, for everybody on the register.** You put in the pay structure once — basic, dearness
allowance, retaining allowance, house rent allowance, other allowances — and each month only what changed:
days of unpaid absence, a bonus, arrears, overtime, a loan instalment. The tool does the rest.

**It keeps the two wage figures apart.** Provident fund is computed on basic wages as section 2(b) of the
1952 Act defines them, together with dearness and retaining allowance, which expressly leaves house rent
allowance out. State insurance is computed on wages as section 2(22) of the 1948 Act defines them, which is
far wider. The same employee therefore has two different wage figures in the same month, and the only way to
get both right is to hold the components separately — which is why the pay structure is not one number.

**It knows the ceilings work in opposite directions.** The provident fund wage ceiling *caps the
contribution*: an employee on ₹30,000 contributes on the ceiling unless they have agreed otherwise. The
state insurance wage limit *decides coverage and does not cap anything*: an employee under the limit
contributes on the whole wage, and an employee whose wage crosses the limit in the middle of a contribution
period goes on contributing to the end of that period — the proviso to rule 50 of the Employees' State
Insurance (Central) Rules, 1950. Getting these the same way round is the classic mistake, and it is the one
this tool is built around.

**It deducts tax the way section 192 says to, not the way a calculator does.** The month's deduction is a
slice of a projection of the whole financial year — gross salary to date, this month, the months that remain,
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

| What | The named rule | What this tool does |
|---|---|---|
| Provident fund contribution | **Employees' Provident Funds and Miscellaneous Provisions Act, 1952**, and under it the **Employees' Provident Funds Scheme, 1952** | Applies your employee and employer rates to the fund wage, capped at your ceiling unless the employee contributes on the whole wage |
| The statutory rate | **Section 6 of the 1952 Act**: ten per cent, which the Central Government is empowered to raise to twelve | Both rates are parameters. Twelve applies to most establishments and ten to the classes in the notification, so the tool asserts neither |
| The split of the employer's share | **Employees' Pension Scheme, 1995** | Takes the pension share out of the employer's contribution on the pension wage, with its own ceiling, and credits the rest to the fund — the "difference" column of the return |
| Deposit-linked insurance | **Employees' Deposit Linked Insurance Scheme, 1976** | Employer contribution at your rate on the insurance wage, with its own ceiling |
| Administrative charges | The charge payable by the employer on fund wages | Your rate on the establishment's total fund wages, with your monthly minimum |
| State insurance rates | **Employees' State Insurance Act, 1948**; **ESI (Central) Rules, 1950, rule 51** | Applies your employee and employer rates to the whole of the month's wages |
| Who is covered | **ESI (Central) Rules, 1950, rule 50**, and the **higher wage limit for an employee with a disability** | Coverage decided against your wage limit; the limit does not cap the contribution |
| Coverage through a contribution period | **Proviso to rule 50** | An employee covered earlier in the period who crosses the limit goes on contributing to the end of it. Contribution periods are 1 April–30 September and 1 October–31 March (rule 2) |
| The lowest-paid pay nothing | **ESI (Central) Rules, 1950, rule 52** | An average daily wage at or below your exemption figure exempts the employee's own share; the employer's share is still payable in full |
| Professional tax — the power to levy | **Article 276 of the Constitution of India** | The levy is a state's own; the tool applies the schedule you enter |
| Professional tax — the ceiling | **Article 276(2)**: two thousand five hundred rupees per person per year | Holds the year's total to your ceiling and says on the payslip when it has bitten |
| Tax deducted from salary | **Income-tax Act, 1961, section 192(1)** — deduct at the average rate on the estimated salary income for the financial year | Projects the year, computes the tax, credits what has been deducted, divides by the months that remain |
| Standard deduction | **Section 16(ia)** | Your figure for the regime, limited to the salary |
| Professional tax as a deduction | **Section 16(iii)** | Deducted where the regime allows it; the new regime does not, and the payslip says so |
| A declaration of other income or a housing loss | **Section 192(2B)**, with particulars in **Form 12BB** under **rule 26C of the Income-tax Rules, 1962** | Taken into the estimate. Other income can only increase the deduction; a loss from house property is the one thing that reduces it, limited by **section 71(3A)** |
| A previous employer in the same year | **Section 192(2)** | Their salary and the tax they deducted are taken in, so the slabs are not applied twice from the bottom |
| Rebate | **Section 87A** | Your rebate and ceiling for the regime, with marginal relief where the regime's rebate carries one |
| Rounding | **Sections 288A and 288B** | Total income and the tax payable are rounded to the nearest ten rupees |
| No permanent account number | **Section 206AA** | Warns that a higher rate is required and that this tool has **not** applied one |
| The deductor's account number | **Section 203A** | Warns if tax is being deducted with no TAN on the establishment |
| The quarterly statement | **Form 24Q** under **rule 31A of the Income-tax Rules, 1962** | Names the quarter each month's deduction belongs to on the remittance sheet |
| The new regime | **Section 115BAC** | Shipped as a year-stamped entry in the config file, with its own allowed deductions |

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
- **No higher rate for a missing PAN.** Section 206AA requires one; this tool warns and does not apply it.
- **Nothing for a resident of sixty or more.** The higher exemption limit is not shipped. Copy the regime in
  the config file, change the first slab and point the employee at the copy.
- **No perquisites, no valuation, no house-rent exemption under section 10(13A).** The tool takes the pay
  components you give it as salary. If an employee has a perquisite or claims a rent exemption, that
  computation is not here.
- **No gratuity, no bonus under the Payment of Bonus Act, no leave encashment, no final settlement.** A
  bonus you pay is an amount you type in; the tool does not work out whether one is due.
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
