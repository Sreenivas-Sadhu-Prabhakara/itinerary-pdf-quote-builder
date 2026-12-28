# Itinerary-to-PDF Quote Builder

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source
tools for micro and small businesses in India and the Philippines.

A tour operator assembles an itinerary in Word, prices it in a spreadsheet, pastes the two together
and sends it. The quotes come out inconsistent, they take an hour each, and the argument on the third
evening of the tour is never about the itinerary — it is about whether the entrance fees were in it.

This builds the itinerary day by day, makes you say of **every single item** whether it is included,
not included, or **not addressed**, prices each line so the arithmetic is on the page, and prints a
branded quote your browser saves as a PDF. It prepares a WhatsApp summary for you to send yourself.

## What it does

**Day blocks, including blocks that span days.** "Days 3–5, Alleppey houseboat" is one block with one
narrative. Price each rate as its own item, so a block that crosses a seasonal rate change carries
both rates and says which nights each one covers. The tool reports a day the itinerary skips and a
day two blocks both claim.

**Three states, never two.** Included, not included, and *not addressed*. An item nobody classified
is not quietly dropped: it is reported to you before you send, and it is printed on the quote under
its own heading, because the gap is what gets argued about.

**Every price line says what it was derived from.** `₹11,200.00 per boat-night × 2 boat-nights`,
beside your own note of the tariff it came from and its date. Per guest, per group, or per unit you
name; per-guest lines can be charged to adults, to children, or to everyone, and the line says which.

**A total that reconciles.** The grand total is the sum of the included price lines plus the tax
amount, recomputed and checked rather than asserted, with the tax base stated. Priced items you have
marked *not included* — a visa fee, an airport tax — are shown to the guest and are **not** in the
total, and the summary says so.

**A tax line you confirm, or a quote that stays DRAFT.** See below.

**A print-ready quote, with no PDF library.** The print view is an A4 stylesheet; your browser's
"Save as PDF" makes the file. Day blocks, the price summary and the terms are each kept whole on one
page, checked in rendered print output rather than assumed.

**A WhatsApp summary that is prepared, never sent.** The tool writes the message and gives you a
`wa.me` link to tap on your own device. "Sent" is something you mark here by hand, dated and
attributed. This tool makes no outbound network call of any kind.

## Who it's for

Inbound and outbound tour operators and travel agents in **India** and the **Philippines** — the ones
without a quoting system, where the person who writes the itinerary is also the person who meets the
flight.

## The rules it implements

| What | Named instrument | What this tool does |
|---|---|---|
| Tax collected at source on an **overseas tour programme package** (India) | **Section 394, Income-tax Act, 2025** (table, serial 8) for amounts received or debited from **1 April 2026**; **section 206C(1G), Income-tax Act, 1961** before that. Source: [text of section 394](https://www.taxsutra.com/lsi/act/section/147080), read 22 Dec 2026. | Prints the provision in force on the quote's own date, the day it was last changed (`IncomeTaxAct2025From` in `internal/quote/taxparams.go`), and says so on the line; a quote made before 1 April 2026 keeps the 1961 Act when reopened. From 1 April 2026 the rate on a tour package is 2% from the first rupee with no threshold (5% without PAN): pick **No threshold**. A confirmed figure dated before 1 April 2026 does not compute on a quote dated from 1 April 2026: the quote stays DRAFT, with the reason, until the current figure is confirmed. The saved figure is not changed. Names the provision. Ships **no rate, no threshold and no effective date.** You enter them, say which circular or Finance Act amendment they came from, date them, and confirm them. |
| **Travel tax** (Philippines) | **Presidential Decree No. 1183 as amended**, collected by **TIEZA** under the **Tourism Act of 2009 (Republic Act No. 9593)** | Names the charge and the authority. Ships **no amount and no exemption list.** You enter the per-passenger amount, how many of the party are taxable and why, and confirm it. |
| Rounding | — | Nearest minor unit (paisa or centavo), halves away from zero. Stated on the quote and tested. |

### Why no rate is shipped

**A guest quoted a stale rate is the failure this tool is arranged around.** The rate, the threshold
and the way the threshold bites under TCS (s.206C(1G) of the 1961 Act, now s.394 of the 2025 Act) have all been changed more than once, by Finance Act
amendment and by circular, with effect from dates that moved after they were announced. The travel
tax has a reduced rate and a list of exemptions that TIEZA administers. Shipping a figure we could not
stand behind — or replacing one guess with another — would put a wrong number on somebody's quote
under an official-looking section number.

So every figure lives in exactly one file, [`internal/quote/taxparams.go`](internal/quote/taxparams.go),
every one of them ships empty, and the gate is structural rather than a warning you can ignore:

- Until you enter the figures, name their source, date them and **confirm** them, the tax line reports
  itself as **NOT COMPUTED** — never as nought, and never as "no tax to pay".
- While it is not computed, every quote is stamped **DRAFT — tax line not verified**, on screen, on
  the printed quote, and in the first line of the WhatsApp message.
- The tax amount is **not** in the total while it is unverified, and the summary says so in words.
- Change any figure after confirming it and the confirmation is cleared: nobody has stood behind the
  new one. Delete a figure or its source note and the quote goes back to DRAFT even though the
  confirmation is still recorded.
- A confirmation older than ninety days is flagged for rechecking.

**The tax computation itself is a different tool's job.** Working out which charge applies, at what
rate, to whom, with which exemption, is the whole subject of the companion Open MSME tool:

```
Travel Tax & TCS Quoter (TCS / TIEZA)
  https://sreenivas-sadhu-prabhakara.github.io/travel-tax-all-quoter-tcs-tieza/
```

This builder deliberately does not reimplement it. It carries one parameter set you confirm — from
that tool, or from the instrument itself — and shows the arithmetic it did with your figure.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o itinerary-pdf-quote-builder .
./itinerary-pdf-quote-builder

# or run it straight from the source directory
go run .

# choose a different port or data file
./itinerary-pdf-quote-builder -addr 127.0.0.1:20323 -data ~/quotes.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open `http://127.0.0.1:20323/`. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

Start under **Your details** (your agency name, contact and accent colour — they head every quote),
then **Quotes → Start the quote**.

To print: **Review & send → Open the print view**, then your browser's Print, choosing "Save as PDF".

## What it stores

One JSON file, at the path given by `-data`, printed when the tool starts and shown in the interface.
It holds your quotes, your guests' names and phone numbers, your prices and your confirmed tax
figures. It is written with owner-only permissions (`0600`) and written atomically — to a temporary
file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you
already had. Back it up by copying that one file. **Whoever can read that file can read your guests'
details**: that is you, and anyone with your login or your backups.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and
it makes **no outbound network call of any kind** — no account, no telemetry, no analytics, no update
check, no third-party script or font, no WhatsApp API, and no connection to any tax portal. The
`wa.me` link is a link you tap; this tool never opens it.

## Scope and accuracy — what it does NOT do

- **It does not tell you what tax to charge.** It ships no rate, no threshold, no exemption list and
  no effective date, and it never will. It applies the figure you confirmed and shows its working.
- **It is not a filing tool.** It submits nothing, files nothing and is connected to no portal.
  Collecting and remitting a tax collected at source, or a travel tax, is a separate obligation this
  tool knows nothing about.
- **It does not send anything.** The WhatsApp message is prepared; you send it.
- **It is not an invoice or a receipt.** A quote is an offer of a price on the terms set out in it.
- **It does not book anything** and holds no supplier rate card. Every figure is one you typed, from
  a quotation you obtained.
- **It knows only what you typed in.** An item you did not add cannot be reported; an item you marked
  included when you meant excluded stays wrong. The review before sending looks for gaps in what you
  entered, not for what you forgot to enter at all.
- **It is not legal, tax or financial advice.** Confirm every figure with the instrument itself, with
  TIEZA, or with your own tax adviser before you send a quote to a guest.
- One currency per quote, Indian rupee or Philippine peso. No exchange-rate conversion: a quote in a
  currency you do not price in is a quote this tool will not pretend to produce.

## Licence

MIT. See [LICENSE](LICENSE).
