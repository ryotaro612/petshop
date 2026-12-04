---
name: carbon
description: Implement or revise petshop's UI so it follows the Carbon Design System (components, tokens, layout, accessibility), checking the official docs, then record what was verified in this skill
---

Build and revise petshop's UI with Carbon, and keep this skill's knowledge current.
Use it for any change to `app/*.templ`, `web/src/carbon.js`, `web/src/theme.scss` or `web/app.css`, and for reviews of the UI against Carbon.

## Sources

Trust only the official sources, and cite the page in what you record:
- Guidelines and component usage: https://carbondesignsystem.com (Elements: color, themes, spacing, typography, 2x grid; Components: each component's Usage, Style and Accessibility tabs).
- Web Components API (tags, attributes, slots, events): https://web-components.carbondesignsystem.com
- Source when the docs are silent: https://github.com/carbon-design-system/carbon (`packages/web-components`, `packages/styles`).

Check the version the project uses (`web/package.json`, `web/pnpm-lock.yaml`) and prefer docs for that version.

## Procedure

1. **Read the code first.** Before changing anything, read:
   - `web/src/carbon.js`: the elements the bundle registers.
   - `web/src/theme.scss`: the theme.
   - `app/*.templ`: where `cds-*` elements and Datastar attributes are used.
   - `web/app.css`: the hand-written styles and the `--cds-*` tokens they use.
   - `test/e2e_test.go`: how the browser tests find Carbon elements.

   List the Carbon elements and tokens in use, and the UI that is hand-made instead of using a Carbon component.
2. **Look up each component or token you touch** in the sources above: its intended use, variants, required attributes and accessibility notes. Fetch the page; do not rely on memory.
3. **Implement**, checking each item below:
   - Use a Carbon component when one fits the need, instead of hand-made HTML. If you keep hand-made UI, style it only with Carbon tokens and say why.
   - Use theme tokens (`var(--cds-…)`) for color, never raw hex values, so the theme stays consistent.
   - Use Carbon's spacing and type scales, not arbitrary sizes.
   - Follow the component's usage guidance: button kinds and their number per view, labels, and states such as disabled and loading.
   - Meet the accessibility notes: labels, roles, focus, and keyboard use.
   - Register each new element in `web/src/carbon.js` with its own file (`…/<component>/<element>.js`), not a folder's `index.js`. Remove imports of elements no template uses anymore.
   - Keep Datastar working, following `AGENTS.md`: patches replace whole elements, so send Carbon elements back with all their attributes.
4. **Verify** with `make test`, and look at every change that affects layout or color before reporting it: run `make dev`, or take screenshots with a throwaway test in `test/` (`newPage`, then `page.Screenshot` into the scratchpad) and delete the test afterwards. Tests do not catch an invisible button or a merged background.
5. **Update this skill** (see below).

## Updating this skill

After each use, add or correct entries under "Verified" and "Deviations":
- Record only what you confirmed in an official source or by running the app or tests, with the source URL or the test that shows it.
- Write one fact per bullet, specific to this project; do not copy general documentation.
- Correct or delete an entry that the docs or the code now contradict.
- Keep the skill short: when an entry turns into a rule that applies to the whole project, move it to `AGENTS.md` or a directory's `CLAUDE.md` instead.

## Verified

- The theme comes from `@carbon/styles` compiled by Vite (`web/src/theme.scss`, White theme). Without it the components render without borders, spacing or colors.
- The UI shell's left panel (side nav) and header use `$background` (https://carbondesignsystem.com/components/UI-shell-left-panel/style/; `.cds--side-nav` in 2.68), so in the White theme they stay White and the content area sits one layer up: `<main>` `--cds-layer-01` (Gray 10), tiles `--cds-layer-02` (White), anything inside a tile `--cds-layer-03`. Do not switch to the Gray 10 theme for a gray content area: the shell then turns Gray 10 too and merges with it.
- Fields take the field token of the layer they sit on (https://carbondesignsystem.com/elements/color/overview/, Layering model): on the Gray 10 content area, `--cds-field-02` (White); `--cds-field` there is Gray 10 and hides the field.
- The theme mixin compiles only theme tokens, not component tokens: `--cds-button-primary` and its kin are undefined in `carbon.css`, so a hand-made control styled with them renders without color (step 1's Create button did). Use the Carbon component instead.
- `cds-button type="submit"` does not submit its form, because its `<button>` sits in shadow DOM outside the form. Submit with `data-on:click="el.closest('form').requestSubmit()"`, which also runs the form's validation and fires its `submit` event for Datastar (`session/session.templ`, `nameForm`; `test/e2e_test.go`, `TestSessions`). Playwright still finds it with `GetByRole("button", Name)`.
- `cds-side-nav-link` takes the `active` attribute for the current page. Datastar sets it with `data-attr:active`, which gives it a value, so tests match any value.
- With `href`, `cds-button` renders its link inside shadow DOM, and Playwright's `GetByRole("link", Name)` does not find it. Locate it as `cds-button[href=…]` (`test/e2e_test.go`, `newSession`).
- Playwright's CSS selectors pierce shadow DOM, so a bare `[href]` also matches the inner `<a>` of `cds-side-nav-link`. Name the element in selectors.
- Carbon's type styles come from `@include type.type-classes()` in `web/src/theme.scss`, which emits `.cds--type-<token>` classes (for example `cds--type-heading-04`, `cds--type-body-01`); it adds about 21 KB to `carbon.css`. Carbon says to use these helpers instead of setting `font-size` or `font-weight` (https://carbondesignsystem.com/elements/typography/code/).
- Navigation to another page uses a link, not a button (https://carbondesignsystem.com/components/link/usage/). `cds-link` with `data-on:click__prevent` navigates through Datastar, and Playwright finds it with `GetByRole("link", Name)`; a browser test confirmed both before error pages moved to unit tests.
- Error pages follow the empty-state pattern for error management: a title, plain words that suggest a fix, and an action, with no error code on the page (https://carbondesignsystem.com/patterns/empty-states-pattern/). The code stays in the HTTP status.
- A link to another page in the app ends with the 16 px "arrow right" icon, and an external link with "launch"; use them consistently (https://carbondesignsystem.com/components/link/usage/, Icon indicator). Put the icon's SVG from `@carbon/icons` in `cds-link`'s `icon` slot with `aria-hidden="true"` (`errorpage/errorpage.templ`, `backToSessions`), as Carbon's own 404 page does.
- Retrieving a small piece of data, such as a status or the balance, gets inline loading in the spot the data will fill, with a short visible label; the loading indicator is for a page or key section processing, especially past three seconds, and skeleton states are for full page loads (https://carbondesignsystem.com/components/inline-loading/usage/, https://carbondesignsystem.com/components/loading/usage/). In 2.68: `<cds-inline-loading status="active">Label…</cds-inline-loading>`; `icon-description` replaces the deprecated `assistive-text`. On failure, an inline notification replaces it (`billing/billing.templ`, `Body`).
- A failure to load or save content gets an inline error notification where the content would be, or above a form's buttons; a field's own error goes on the field, and a missing page gets an error page. The title says what cannot be done, without a period, and the body gives the user action, which is mandatory for errors; hide the close button when nothing lies beneath (https://carbondesignsystem.com/components/notification/usage/). In 2.68: `<cds-inline-notification kind="error" hide-close-button title="…" subtitle="…">` (`billing/billing.templ`, `unavailable`).

## Deviations

UI that does not use Carbon components yet; replace it when the area is next changed, after checking the component's docs:
- **Name field:** step 1 uses a plain `<input>` (`session/session.templ`); Carbon has `cds-text-input`, whose own error state would replace the hand-made message. Its inner input is in shadow DOM too, so check that the form still sends its value before switching.
- **Search box:** the sessions page uses a plain `<input type="search">`; Carbon has `cds-search`. `data-bind` on Carbon inputs is not verified.
- **Step indicator:** a hand-made list; Carbon has a progress indicator (`cds-progress-indicator`).
- **Session tiles:** hand-made; Carbon has clickable tiles (`cds-clickable-tile`).
