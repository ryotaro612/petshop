// The Carbon Web Components the templates use, and Carbon's theme tokens.
// Vite bundles them into app/static/carbon.js and app/static/carbon.css, which
// the Go binary embeds and serves under /static/.
import "./theme.scss";
import "@carbon/web-components/es/components/button/button.js";
import "@carbon/web-components/es/components/link/link.js";
import "@carbon/web-components/es/components/inline-loading/inline-loading.js";
import "@carbon/web-components/es/components/notification/inline-notification.js";
import "@carbon/web-components/es/components/ui-shell/header.js";
import "@carbon/web-components/es/components/ui-shell/header-name.js";
import "@carbon/web-components/es/components/ui-shell/header-menu-button.js";
import "@carbon/web-components/es/components/ui-shell/side-nav.js";
import "@carbon/web-components/es/components/ui-shell/side-nav-items.js";
import "@carbon/web-components/es/components/ui-shell/side-nav-link.js";
