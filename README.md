<p align="center"><img src="web/public/favicon.svg" width="72" alt=""></p>
<h1 align="center">Pocket Home</h1>
<p align="center">Look after your home on your own server: the boiler, the roof, the washing machine and everything else that needs a service now and then, with their model, warranty, manual and history — and the house plants, with when to water, feed and repot them. Upkeep that comes back (a boiler service every year, AC filters every three months, smoke alarms every month) reminds you before it is due, and marking it done writes the log and sets the next date. The log keeps every repair, improvement and purchase with who did it and what it cost; meter readings turn into use per month. Costs book themselves in Pocket Money, due dates show up in Pocket Calendar, manuals and invoices come from Pocket Documents, and Pocket AI can tell you what is due this week.<br>One Go binary, one SQLite file, one volume. Part of the Pocket apps; works on its own too.</p>
<p align="center">
  <a href="https://github.com/abjelosevic88/pocket-homelab-home/actions"><img src="https://github.com/abjelosevic88/pocket-homelab-home/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/abjelosevic88/pocket-homelab-home/pkgs/container/pocket-homelab-home"><img src="https://img.shields.io/badge/ghcr.io-amd64%20%7C%20arm64%20%7C%20armv7-blue" alt="image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-green" alt="MIT"></a>
</p>

---

<p align="center"><img src="docs/screenshots/desktop-overview.png" width="900" alt="The overview: what needs doing, what is coming up, what was done lately, what it cost this year"></p>

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-thing.png" alt="An appliance: its upkeep, history, details and papers"></td>
    <td width="50%"><img src="docs/screenshots/desktop-meter.png" alt="A meter: use per month and every reading"></td>
  </tr>
  <tr>
    <td align="center"><sub>Every appliance with its upkeep, history, warranty, manual and the invoice from Pocket Documents.</sub></td>
    <td align="center"><sub>Meter readings become use per month, in units or money, against the year before.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-plants.png" alt="Plants by room: what to water today, one tap for Watered"></td>
    <td width="50%"><img src="docs/screenshots/phone-plants.png" alt="The plants on a phone"></td>
  </tr>
  <tr>
    <td align="center"><sub>House plants by room: what needs water today, one tap for <i>Watered</i>, or water them all at once.</sub></td>
    <td align="center"><sub>Care suggested for each plant's kind and light: water, feed, mist, turn, prune, check for pests, repot.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/screenshots/desktop-log.png" alt="The log: spending per month and by kind, every entry"></td>
    <td width="50%"><img src="docs/screenshots/phone-overview.png" alt="The overview on a phone"></td>
  </tr>
  <tr>
    <td align="center"><sub>The log: what the house cost per month and by kind; each cost can be a Pocket Money transaction.</sub></td>
    <td align="center"><sub>Made for the phone too: the + button logs work, adds upkeep or a meter reading.</sub></td>
  </tr>
</table>

## What it does

- **Appliances and parts of the house**: brand, model, serial number, where it is, when it was bought and installed, the price, the warranty (a reminder 30 days before it ends) and the manual — a link, or the PDF kept in Pocket Documents.
- **Upkeep that comes back**: every N days, weeks, months or years, or once. Due soon, due today, overdue; mark it done (with the cost and who did it) and the next date is counted from the day you did it. Skip a time, or move it a few days.
- **Suggested upkeep**: pick an appliance and get the usual jobs for it — a boiler service, bleeding radiators, the dishwasher filter, the anode rod — or ask Pocket AI for its exact model.
- **House plants**: each plant with its room, light, pot and history, and its care — water, fertilise, mist, rotate, prune, check for pests, repot — suggested for its kind and light (the kind guessed from its name). One tap for *Watered*, or water everything that is due at once; plant care is on the same due list, daily message and calendar as the rest of the house.
- **The log**: repairs, services, improvements, checks and purchases (and plant care, kept out of the way unless you ask); spending per month, by kind and per appliance.
- **Meters**: electricity, water, gas, heating, solar, oil. Readings turn into use per month (spread over the days between readings), a cost per year with your price per unit, and a comparison with the year before. A monthly reminder to read them.
- **Pros**: the plumber, the electrician, the chimney sweep, with their work and what it cost; pick them from Pocket Contacts.
- **More than one home**: a house, a flat, a weekend cottage — each with its own currency, notes (where the water and gas shut-offs are) and papers.
- **One message a day** when something becomes due, plants need water, a warranty ends or a meter needs reading (Apprise, ntfy or a JSON webhook).
- **Everyone their own, or shared**: each person has their own homes, settings and connections; admins see no one else's. With Pocket Core, the owner can share a home with a partner, a space or everyone at home (Edit → *Shared with*): everything in it follows, and the people it is shared with see it, mark upkeep and plant care done, log work and read the meters (the log says who did it). Changing or deleting the home and what is in it, and who it is shared with, stays with the owner.
- **Export and import** as JSON (idempotent), the log as CSV, a whole-database backup for admins.

## Run it

```sh
docker run -d --name pocket-home -p 8080:8080 -v ./data:/data \
  -e BASE_URL=https://home.example.com -e SECURE_COOKIES=true \
  ghcr.io/abjelosevic88/pocket-homelab-home:latest
```

or `docker compose up -d` with [docker-compose.yml](docker-compose.yml). Open it, create the first account and add your home. All options: [docs/configuration.md](docs/configuration.md). API: [docs/api.md](docs/api.md).

## With Pocket Core

Set `CORE_URL` and `CORE_REGISTRATION_KEY` and Home joins the box: people sign in with Pocket Core, and through app links each person's home reaches their own Pocket apps with nothing to paste:

| App | What Home does there | Scopes |
|---|---|---|
| Pocket Money | a cost in the log becomes a transaction on your account; edits follow, delete removes it | `accounts:read`, `transactions:write` |
| Pocket Calendar | upkeep (and, if you like, plant care) due dates as all-day events, moved when the date changes | `calendar:read`, `calendar:write` |
| Pocket Tasks | “Add to my tasks” on a job, with its due date and a link back | `tasks:write` |
| Pocket Contacts | pick a pro from your address book | `contacts:read` |
| Pocket Documents | keep a manual, warranty card or invoice with an appliance, a repair or a home | `documents:read` |
| Pocket Inventory | link an appliance to its item on your shelves | `items:read` |
| Pocket AI | upkeep suggestions for an exact model; the Ask button on every page | inference |

Other apps can read your home (`home:read`: Pocket AI's “what is due this week?” and “which plants need water?”, Pocket Day's journal) or log work for you (`home:write`: a repair booked elsewhere, a smart meter's reading, “I watered the plants”). Events on the bus: `home.job_done`, `home.job_due`, `home.record_added`, `home.reading_added`, `home.thing_saved`, `home.warranty_ending`, `home.plant_saved`, `home.plant_cared`, `home.plant_care_due`. Without Core every connection can be made directly with a URL and a token; the Core-only choices stay visible, greyed out.

Pocket Search, Pocket Day and Pocket Hub find Home on their own, with nothing to set up in any of them: your homes, appliances, upkeep, the log, pros, plants and meters turn up in Search (`!home boiler`, `!house gutters`), Hub shows a "Home upkeep" widget with what is late or due soon and the plants that need water today, and a quick line typed in Hub becomes a one-off upkeep job ("Cabin: fix the gate latch"; with one home the name is not needed). The home's day is offered the same way (Pocket Day keeps its own reading through `home:read` for now). The routes are in [docs/api.md](docs/api.md#pocket-search-pocket-day-and-pocket-hub).

## Develop

```sh
make dev     # API on :8080 with demo data + Vite on :5173
make test    # go vet, go test, tsc
make         # web + binary
```

MIT licensed. Upkeep suggestions are general guidance; the manual of your model comes first, and gas, electrics and roofs are work for a qualified person.
