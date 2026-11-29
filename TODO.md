# TODO – needforheat-manual-server

Open work for this repository. Done items are removed; what the server can do is in the [README](README.md#features).

Items that touch several repositories are written out in full in one *lead* repository; the others list them with a link (→). Keep the details up to date in the lead repository only.

## Soon: robustness and correctness

- [ ] <a id="msrobust"></a>**Robust manual server.** A wrong folder layout in one repository should not break the rest; return a friendly 404 page for missing manuals (optionally with contact information). Also affects: needforheat-manuals.

## Later: features and ideas

- [ ] <a id="watch"></a>**Update on file changes.** Watch the manual source and update without a reload request.
- [ ] <a id="titles"></a>**Page titles from `display_names.json`.** Take the title in the page's language automatically when generating HTML.
- [ ] <a id="private"></a>**Private git repositories.** Support authentication for private manual sources.

- [ ] → Finish the rename from Twomes to NeedForHeat — see [needforheat-generic-firmware](https://github.com/energiegedrag-nl/needforheat-generic-firmware/blob/main/TODO.md#rename)
- [ ] → CONTRIBUTING.md with the branching workflow — see [needforheat-generic-firmware](https://github.com/energiegedrag-nl/needforheat-generic-firmware/blob/main/TODO.md#contrib)
- [ ] → Language in the path, so relative links work — see [needforheat-manuals](https://github.com/energiegedrag-nl/needforheat-manuals/blob/prd/TODO.md#lang)
