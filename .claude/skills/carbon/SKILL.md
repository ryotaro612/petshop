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
- `cds-button type="submit"` does not submit its form, because its `<button>` sits in shadow DOM outside the form. Submit with `data-on:click="el.closest('form').requestSubmit()"`, which also runs the form's validation and fires its `submit` event for Datastar (`project/naming/naming.templ`, `nameForm`; `test/e2e_test.go`, `TestProjects`). Playwright still finds it with `GetByRole("button", Name)`.
- A clickable tile cannot contain its own links or buttons; Carbon allows internal actions only in a base tile (https://carbondesignsystem.com/components/tile/usage/, Clickable). The project tiles hold two actions, open and the overflow menu, so they are base tiles: a link wraps the preview and name and shows `--cds-focus` on focus, and the tile has no hover of its own (`project/list.templ`, `projectTile`).
- Delete is "a danger button, or a danger option in a menu", confirmed in a danger modal (https://carbondesignsystem.com/patterns/common-actions/). Project tiles put Delete in the overflow menu as a plain menu item, since Carbon makes the danger state optional ("can be applied", https://carbondesignsystem.com/components/menu/usage/) and the user did not want a red item on every open; one shared `cds-modal` takes the project from signals, names it and what goes with it, and the server removes the tile and closes it, with no success notification: the user found it unnecessary, since the tile disappearing shows the result (`project/list.templ`, `deleteModal`; `test/e2e_test.go`, "deletes a project after confirming"). The user chose no type-the-name field, a moderate-impact confirmation, because a personal tool does not need it. Focus starts on Cancel (`data-modal-primary-focus`) so Enter does not delete. The modal guidelines rule out the browser's `confirm()`, whose OK/Cancel labels are vague (https://carbondesignsystem.com/components/modal/usage/).
- `cds-overflow-menu` in 2.68 draws no icon of its own: put the 16 px `overflow-menu--vertical` SVG in its `icon` slot with `class="cds--overflow-menu__icon"`, which sizes and colors it; without the class it renders as a speck. With `enable-v12-overflowmenu` it composes Carbon's Menu (https://carbondesignsystem.com/components/menu/usage/): a direct `cds-menu` child holding `cds-menu-item label="…"`; keyboard activation calls the item's `click()`, so `data-on:click` covers mouse and keyboard. Opening it focuses the first item, so a lone `kind="danger"` item shows the red "danger hover and focus" state at once. Its `label` names the trigger for Playwright's `GetByRole("button")`, and items are `GetByRole("menuitem")`.
- `cds-menu-item` takes an icon in its `render-icon` slot, drawn left of the label; the Delete item uses the 16 px `trash-can` SVG from `@carbon/icons` with `aria-hidden="true"`, since the label already names the action (`project/list.templ`, `projectTile`).
- A project's steps use Carbon's interactive progress indicator, which fits "a linear process that can be organized into three or more steps" and complements back/next navigation (https://carbondesignsystem.com/components/progress-indicator/usage/). Each `cds-progress-step` gets an explicit `state` (complete, current, incomplete) from the project's data and `disabled` when its page does not exist yet. In 2.68 the steps are clickable only when the indicator's `onChange` property is a function, so `data-init="el.onChange = () => {}"` sets one, and `data-on:change` navigates to the clicked step's `data-href` (`project/steps.templ`, `StepIndicator`; `test/e2e_test.go`, `TestImageStep`).
- "Next" that only opens another page is a link with the arrow-right icon, not a button: "Do not use buttons as navigational elements. Instead, use links when the desired action is to take the user to a new page" (https://carbondesignsystem.com/components/button/usage/). Once Next also saves or validates, Carbon's wizard pattern applies instead: a primary Next at the bottom right with a secondary Back (`project/naming/naming.templ`).
- `carbon.js` is a module script, which runs after the first paint, so an undefined `cds-modal` shows its heading, text and buttons as plain text until it upgrades; a reload flashed the delete modal. Hide it with `cds-modal:not(:defined) { display: none; }` (`web/projects.css`), confirmed by a screenshot with `carbon.js` blocked.
- `cds-modal` opens and closes with Datastar through `data-attr:open="$signal"`, with `data-on:cds-modal-closed` resetting the signal when the user closes it (Esc, the close button, or a footer button with `data-modal-close`); `data-modal-primary-focus` picks the element focused on open.
- The default search style hides its label visually (`.cds--search .cds--label` is visually hidden in `@carbon/styles`), so `cds-search`'s `label-text` is for screen readers only, as Carbon intends (https://carbondesignsystem.com/components/search/usage/).
- `cds-search` works with Datastar's `data-bind` and `data-on:input` (`test/e2e_test.go`, `TestProjects`, "filters the tiles by name"). Give a field and a button in one row the same size, `size="md"` (40 px), so they line up; a `cds-button` is `lg` (48 px) by default. On the Gray 10 content area, set `--cds-field: var(--cds-field-02)` on `cds-search`, since it draws its background from `--cds-field`.
- `cds-side-nav-link` takes the `active` attribute for the current page. Datastar sets it with `data-attr:active`, which gives it a value, so tests match any value.
- With `href`, `cds-button` renders its link inside shadow DOM, and Playwright's `GetByRole("link", Name)` does not find it. Locate it as `cds-button[href=…]` (`test/e2e_test.go`, `newProject`).
- Playwright's CSS selectors pierce shadow DOM, so a bare `[href]` also matches the inner `<a>` of `cds-side-nav-link`. Name the element in selectors.
- Carbon's type styles come from `@include type.type-classes()` in `web/src/theme.scss`, which emits `.cds--type-<token>` classes (for example `cds--type-heading-04`, `cds--type-body-01`); it adds about 21 KB to `carbon.css`. Carbon says to use these helpers instead of setting `font-size` or `font-weight` (https://carbondesignsystem.com/elements/typography/code/).
- Navigation to another page uses a link, not a button (https://carbondesignsystem.com/components/link/usage/). `cds-link` with `data-on:click__prevent` navigates through Datastar, and Playwright finds it with `GetByRole("link", Name)`; a browser test confirmed both before error pages moved to unit tests.
- Error pages follow the empty-state pattern for error management: a title, plain words that suggest a fix, and an action, with no error code on the page (https://carbondesignsystem.com/patterns/empty-states-pattern/). The code stays in the HTTP status.
- A link to another page in the app ends with the 16 px "arrow right" icon, and an external link with "launch"; use them consistently (https://carbondesignsystem.com/components/link/usage/, Icon indicator). Put the icon's SVG from `@carbon/icons` in `cds-link`'s `icon` slot with `aria-hidden="true"` (`errorpage/errorpage.templ`, `backToProjects`), as Carbon's own 404 page does.
- Retrieving a small piece of data, such as a status or the balance, gets inline loading in the spot the data will fill, with a short visible label; the loading indicator is for a page or key section processing, especially past three seconds, and skeleton states are for full page loads (https://carbondesignsystem.com/components/inline-loading/usage/, https://carbondesignsystem.com/components/loading/usage/). In 2.68: `<cds-inline-loading status="active">Label…</cds-inline-loading>`; `icon-description` replaces the deprecated `assistive-text`. On failure, an inline notification replaces it (`billing/billing.templ`, `Body`).
- A button's save or create gets inline loading in the button's place, "in the same spot as the content it replaced", labeled "Saving…" while active and "Saved" when finished; the finished state lasts 1.5 seconds, then `cds-inline-loading` fires `cds-inline-loading-onsuccess` (https://carbondesignsystem.com/components/inline-loading/usage/). Step 1's form swaps the Save button and the inline loading in one 48 px slot through a `$nameStatus` signal, so nothing shifts (`project/naming/naming.templ`, `nameForm`; `test/e2e_test.go`, "renames a project"). Datastar morphs a patched form into the shown one, so an unchanged `data-signals` attribute does not run again: each response sets `$nameStatus` itself.
- A failure to load or save content gets an inline error notification where the content would be, or above a form's buttons; a field's own error goes on the field, and a missing page gets an error page. The title says what cannot be done, without a period, and the body gives the user action, which is mandatory for errors; hide the close button when nothing lies beneath (https://carbondesignsystem.com/components/notification/usage/). In 2.68: `<cds-inline-notification kind="error" hide-close-button title="…" subtitle="…">` (`billing/billing.templ`, `unavailable`).

## Deviations

UI that does not use Carbon components yet; replace it when the area is next changed, after checking the component's docs:
- **Name field:** step 1 uses a plain `<input>` (`project/naming/naming.templ`); Carbon has `cds-text-input`, whose own error state would replace the hand-made message. Its inner input is in shadow DOM too, so check that the form still sends its value before switching.
- **Step 2's upload form:** a plain `<input type="file">` and plain checkboxes (`project/illustration/illustration.templ`); Carbon has `cds-file-uploader` and `cds-checkbox`. Their inputs sit in shadow DOM, so check that the multipart form still carries the file and the boxes before switching (`test/e2e_test.go`, `TestImageStep`, proves the plain form works).
- **Step 2's preview backgrounds:** literal white, black and a checkerboard (`web/illustration.css`), not theme tokens, on purpose: they stand for desktops, not for the UI's layers.
- **Project tile container:** a styled `<article>`; Carbon's base tile, `cds-tile`, could hold the same content. It must stay a base tile, not `cds-clickable-tile`, because it holds the overflow menu.
- **After a delete:** the common-actions pattern says to "animate the removal of the data from the list or page and present a success notification" (https://carbondesignsystem.com/patterns/common-actions/). The tile disappears at once, and there is no success notification, by the user's choice.
