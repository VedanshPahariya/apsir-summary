# Open questions

Copied from the build prompt §1.3. Non-blocking; defaults in brackets.

- **Q-D1 Formulas.** Every formula in Section 8 awaits the owner. [Provisional set `be_v1` from BE §9.4 and §9.9; 2 decimal places, round half away from zero.]
- **Q-D2 UI design and flow.** [Developer console only, Section 12.]
- **Q-D3 Name script.** Will player, team or ground names be written in Devanagari? [No. PDF embeds Noto Sans for Latin text.]
- **Q-D4 Logo.** Answered 2026-12-30: the owner supplied the logo (445 × 433 px). A larger PNG (1024 px or more) would make the biggest icon sizes sharper; run `go run ./scripts/setlogo <file>`.
- **Q-D5 Code signing.** Is a Windows code-signing certificate available? [Unsigned builds; the signing step is skipped when no certificate is configured.]
- **Q-D6 Updates.** How does a user get a new version after a 426? [No auto-update in v1; show the server's message.]
- **Q-D7 Encryption at rest.** [No. Windows account security and BitLocker are relied on.]
- **Q-D8 Backup retention.** [Hourly while data changes, keep 24; daily, keep 14; pre-migration, keep 5; pre-restore, keep 5; manual kept until deleted.]
- **Q-D9 PDF page.** [Scoresheet: two A4 landscape pages, one innings each. Exported tables: A4, continue with repeated headers.]
- **Q-D10 Language.** [English UI only.]
- **Inherited from BE:** Q1 (bowler runs include wides and no-balls) is a formula choice; Q2 (`innings_overs` optional) is supported; Q3 (email scorecard) is covered by local PDF export; Q5 (30-day offline limit) is read from the grant.

## Raised during the build

- **Q-D11 Offline development without the backend.** The backend is still being built. Data entry needs reference data, which only sync delivers (DA12). [A **dev-only** seed (`upca-cli seed-fake`, `DevService.SeedFakeData`) inserts reference rows and marks the snapshot complete in a local dev profile. It is refused in release builds and never synced.]
- **Q-D12 Batting strike rate with missing balls.** [Σruns ÷ Σballs over rows where balls was recorded.]
