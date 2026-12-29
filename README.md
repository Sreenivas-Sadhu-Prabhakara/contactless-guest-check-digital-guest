# Contactless Guest Check-In & Digital Guest Register

A single-binary tool for small Indian hotels, lodges, guesthouses and homestays
(roughly 5–40 rooms) that must keep a police-inspectable guest register. Part of
**Open MSME** — free, open-source tools for micro and small businesses in India
and the Philippines.

It runs on the hotel's own machine, serves a small web interface on the loopback
address, and keeps everything in one plain JSON file. It makes **no outbound
network call of any kind**: no telemetry, no update check, no connection to any
government portal.

## What it does

- **Contactless check-in.** A guest scans a QR at the desk (or on a tablet) and
  fills their own registration card — name, address, nationality, ID document,
  purpose, vehicle, stay dates — and signs on screen. The card lands in a desk
  inbox. **Nothing a guest typed is in the register until the desk checks it
  against the ID and commits it.**
- **A tamper-evident, append-only register.** Entries are never edited or
  deleted; a correction is a new entry that supersedes the old one and says why.
  Every entry is SHA-256 hash-chained to the one before it, and a built-in check
  re-walks the chain and names the first entry that does not hold.
- **The inspector's two questions.** *Who was here on a day?* returns everyone
  **present** that day (including a guest who arrived earlier and has not left —
  not just those who checked in on it). *Where is a named guest?* matches
  loosely, ignoring case, spaces and punctuation. Any date range exports to CSV.
- **The Form III clock.** For every foreign national and every OCI cardholder,
  it works out the 24-hour deadline to report the **arrival** (from the moment
  of arrival, not from when the entry was typed) and the **departure**. It
  prepares the details; it does not file. You file on the portal and record the
  reference it returns — only then is the report shown as filed.

## Who it's for

Small lodging businesses in India that keep a guest register and occasionally
take foreign guests, where the person at reception is also the person who would
face the penalty for a missed Form III.

## The rules it implements

The catalog entry was written against the old Form C regime. That regime is
gone. The figures below were verified against sources on **22 December 2026** and
are each also an **editable setting** inside the tool, shown with their source in
the interface (not only here), so an unsourced or changed number is never a
silent assertion.

| What | Value used | Source (effective 1 Sep 2025) |
|------|------------|-------------------------------|
| Report a foreigner's **arrival** | within **24 hours**, on **Form III** | Immigration and Foreigners Rules, 2025, rule 17 & Form III — https://www.thc.nic.in/Central%20Governmental%20Rules/Immigration%20and%20Foreigners%20Rules,%202025..pdf |
| Report the **departure** | within **24 hours** | Immigration and Foreigners Rules, 2025 — same PDF |
| **OCI cardholders** | reportable too | Immigration and Foreigners Rules, 2025 — same PDF |
| Keep the signed **record** | at least **1 year**, electronically | Immigration and Foreigners Rules, 2025 — same PDF |
| **Penalty** (shown, not calculated) | up to Rs 3,00,000, or up to 3 years, or both | law-firm note — https://www.lkslaw.com/insights/articles/india-s-immigration-act-one-year-on-what-employers-need-to-know |

**Form C no longer exists.** Since 1 September 2025 it is Form III, filed online;
the Registration of Foreigners Act and its Rules were replaced by the Immigration
and Foreigners Act, 2025 and the Immigration and Foreigners Rules, 2025.

Whether the old **Sarais Act, 1867** register format still governs was **not
settled** when this was written, and prescribed register columns differ by state.
So the register layout this tool prints is **its own working layout**, not a
reproduction of any prescribed form — the interface, this README and the docs all
say so. Check it against the format your local police require.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o contactless-guest-check-digital-guest .
./contactless-guest-check-digital-guest
# or: go run .
# different port / data file:
./contactless-guest-check-digital-guest -addr 127.0.0.1:20736 -data ~/guest-register.json
# tests:
go test ./...
```

Open `http://127.0.0.1:8080/` at the desk. It binds to loopback, so it is not
reachable from the network unless you deliberately change `-addr`. The data file
holds names, addresses and identity numbers; it is written **readable by its
owner only**, and atomically (temp file then rename) so an interrupted write
cannot corrupt it. An empty or damaged file is refused on open.

## Scope and accuracy — what it does NOT do

- It does **not** file Form III or submit anything anywhere. It prepares the
  details and records what you filed. For the filing itself use the government
  portal and the companion Open MSME tool *C-Form / Form III auto-filer for
  foreign guests*.
- It does **not** decide anyone's immigration status and is **not legal advice**.
  A "reportable" flag is a prompt that cites its rule; it never claims to make you
  compliant. A blank citizenship answer is flagged, never treated as "no Form III
  needed".
- Its printed register columns are the tool's **own** layout, not a prescribed
  police form. The penalty figure is shown for context, from a law-firm note, and
  is not calculated against — confirm it against the current statute.
- The self-check-in link reaches only devices that can reach this machine on the
  network (a desk tablet, or phones on the hotel Wi-Fi if you bind to a network
  address). A phone on mobile data cannot reach it, and nothing here syncs
  between machines — there is no server.

## Licence

MIT. See [LICENSE](LICENSE).
