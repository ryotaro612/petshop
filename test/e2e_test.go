// Package test holds the end-to-end tests: TestMain serves the app with
// app.NewMux and drives it with Chromium through playwright-go. `make test`
// builds the static files into app/static/ and installs Chromium first.
package test

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/ryotaro612/petshop/app"
)

var (
	baseURL string
	browser playwright.Browser
	expect  = playwright.NewPlaywrightAssertions()
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run starts the app and the browser, runs the tests, and stops both. It
// returns instead of exiting so that the deferred cleanups run.
func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "petshop-e2e-")
	if err != nil {
		return fail("temp dir", err)
	}
	defer os.RemoveAll(dir)
	db, err := app.OpenDB(filepath.Join(dir, "e2e.duckdb"))
	if err != nil {
		return fail("database", err)
	}
	defer db.Close()
	// No Runpod key: the tests must never send paid requests.
	server := httptest.NewServer(app.NewMux("", db))
	defer server.Close()
	baseURL = server.URL

	pw, err := playwright.Run(&playwright.RunOptions{SkipInstallBrowsers: true})
	if err != nil {
		return fail("start playwright (run `make test` to install Chromium)", err)
	}
	defer pw.Stop()
	browser, err = pw.Chromium.Launch()
	if err != nil {
		return fail("launch chromium", err)
	}
	defer browser.Close()

	return m.Run()
}

func fail(what string, err error) int {
	fmt.Fprintf(os.Stderr, "%s: %v\n", what, err)
	return 1
}

// newPage opens a page in a fresh browser context, so parallel tests share no
// cookies or state, and returns it with the app's base URL.
func newPage(t *testing.T, opts ...playwright.BrowserNewContextOptions) (playwright.Page, string) {
	t.Helper()
	ctx, err := browser.NewContext(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ctx.Close() })
	page, err := ctx.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	return page, baseURL
}

func goTo(t *testing.T, page playwright.Page, url string) {
	t.Helper()
	if _, err := page.Goto(url); err != nil {
		t.Fatal(err)
	}
}

func TestSidebar(t *testing.T) {
	t.Parallel()

	t.Run("highlights the page being shown", func(t *testing.T) {
		t.Parallel()
		tests := []struct {
			path, active, inactive string
		}{
			{path: "/", active: "/", inactive: "/billing"},
			{path: "/billing", active: "/billing", inactive: "/"},
		}
		for _, tt := range tests {
			t.Run(tt.path, func(t *testing.T) {
				t.Parallel()
				page, base := newPage(t)
				goTo(t, page, base+tt.path)
				links := page.Locator("cds-side-nav-link")
				if err := expect.Locator(links.And(page.Locator(`[href="`+tt.active+`"]`))).ToHaveAttribute("active", ""); err != nil {
					t.Error(err)
				}
				if err := expect.Locator(links.And(page.Locator(`[href="`+tt.inactive+`"]`))).Not().ToHaveAttribute("active", ""); err != nil {
					t.Error(err)
				}
			})
		}
	})

	t.Run("navigates to the billing page", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/")
		if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Billing"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Page(page).ToHaveTitle("Billing · petshop"); err != nil {
			t.Error(err)
		}
	})

	t.Run("opens from the menu button on a narrow screen", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t, playwright.BrowserNewContextOptions{
			Viewport: &playwright.Size{Width: 390, Height: 640},
		})
		goTo(t, page, base+"/")
		nav := page.Locator("cds-side-nav")
		if err := expect.Locator(nav).Not().ToHaveAttribute("expanded", ""); err != nil {
			t.Fatal(err)
		}
		if err := page.Locator("cds-header-menu-button").Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(nav).ToHaveAttribute("expanded", ""); err != nil {
			t.Error(err)
		}
	})
}

func TestHeader(t *testing.T) {
	t.Parallel()
	page, base := newPage(t)
	goTo(t, page, base+"/")
	if err := expect.Locator(page.Locator("cds-header-name")).ToHaveText("Petshop"); err != nil {
		t.Error(err)
	}
}

func TestServerCheck(t *testing.T) {
	t.Parallel()
	page, base := newPage(t)
	goTo(t, page, base+"/")
	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Check the server"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#health")).ToHaveText("Server: ok"); err != nil {
		t.Error(err)
	}
}
