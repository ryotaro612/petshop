// Package test holds the end-to-end tests: TestMain serves the app with
// app.NewMux and drives it with Chromium through playwright-go. `make test`
// builds the static files into app/static/ and installs Chromium first.
package test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/ryotaro612/petshop/app"
)

var (
	baseURL string
	browser playwright.Browser
	expect  = playwright.NewPlaywrightAssertions()
	// anyValue matches an attribute that is present, whatever its value.
	anyValue = regexp.MustCompile(`.*`)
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

// navEntry is the sidebar entry (a link or a menu item) that leads to href.
func navEntry(page playwright.Page, href string) playwright.Locator {
	// Playwright's CSS also matches inside shadow DOM, so name the Carbon
	// elements; a bare [href] would match their inner <a> too.
	return page.Locator(`:is(cds-side-nav-link, cds-side-nav-menu-item)[href="` + href + `"]`)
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
			{path: "/history", active: "/history", inactive: "/"},
			{path: "/billing", active: "/billing", inactive: "/"},
		}
		for _, tt := range tests {
			t.Run(tt.path, func(t *testing.T) {
				t.Parallel()
				page, base := newPage(t)
				goTo(t, page, base+tt.path)
				if err := expect.Locator(navEntry(page, tt.active)).ToHaveAttribute("active", anyValue); err != nil {
					t.Error(err)
				}
				if err := expect.Locator(navEntry(page, tt.inactive)).Not().ToHaveAttribute("active", anyValue); err != nil {
					t.Error(err)
				}
			})
		}
	})

	t.Run("navigates without reloading the page, and back", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/")
		// A full reload would drop this marker; Datastar navigation keeps it.
		if _, err := page.Evaluate("window.notReloaded = true"); err != nil {
			t.Fatal(err)
		}
		if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Billing"}).Click(); err != nil {
			t.Fatal(err)
		}
		heading := page.GetByRole("heading", playwright.PageGetByRoleOptions{Level: playwright.Int(1)})
		if err := expect.Locator(heading).ToHaveText("Billing"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Page(page).ToHaveTitle("Billing · Petshop"); err != nil {
			t.Error(err)
		}
		if err := expect.Page(page).ToHaveURL(base + "/billing"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/billing")).ToHaveAttribute("active", anyValue); err != nil {
			t.Error(err)
		}
		if kept, err := page.Evaluate("window.notReloaded === true"); err != nil || kept != true {
			t.Errorf("the page was reloaded (marker = %v, err = %v)", kept, err)
		}

		if _, err := page.GoBack(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(heading).ToHaveText("Video Generation"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/")).ToHaveAttribute("active", anyValue); err != nil {
			t.Error(err)
		}
	})

	t.Run("expands the Videos menu like an accordion", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/billing")
		menu := page.Locator(`cds-side-nav-menu[title="Videos"]`)
		if err := expect.Locator(menu).Not().ToHaveAttribute("expanded", anyValue); err != nil {
			t.Fatal(err)
		}
		if err := menu.GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Videos"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(menu).ToHaveAttribute("expanded", anyValue); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/history")).ToBeVisible(); err != nil {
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

func TestBilling(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		open func(t *testing.T, page playwright.Page, base string)
	}{
		{name: "loads on first visit", open: func(t *testing.T, page playwright.Page, base string) {
			goTo(t, page, base+"/billing")
		}},
		{name: "loads after navigating from the sidebar", open: func(t *testing.T, page playwright.Page, base string) {
			goTo(t, page, base+"/")
			if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Billing"}).Click(); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page, base := newPage(t)
			tt.open(t, page, base)
			// The tests run without a Runpod key, so each fragment asks for one.
			for _, id := range []string{"#billing-balance", "#billing-usage"} {
				if err := expect.Locator(page.Locator(id)).ToContainText("Set RUNPOD_API_KEY"); err != nil {
					t.Errorf("%s: %v", id, err)
				}
			}
		})
	}
}

func TestVideoGeneration(t *testing.T) {
	t.Parallel()

	t.Run("updates the lengths and the price for the chosen model", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/")
		price := page.Locator(".estimate-price")
		// The default model, WAN 2.5, starts at 3 seconds for $0.05 per second.
		if err := expect.Locator(price).ToHaveText("Estimated cost: $0.15 per video"); err != nil {
			t.Fatal(err)
		}
		if _, err := page.Locator("#model").SelectOption(playwright.SelectOptionValues{Values: &[]string{"wan-2-2-i2v-720"}}); err != nil {
			t.Fatal(err)
		}
		// WAN 2.2 has no 3-second clip, so the length falls back to 5 seconds.
		if err := expect.Locator(price).ToHaveText("Estimated cost: $0.30 per video"); err != nil {
			t.Fatal(err)
		}
		if _, err := page.Locator("#duration").SelectOption(playwright.SelectOptionValues{Values: &[]string{"10"}}); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(price).ToHaveText("Estimated cost: $0.60 per video"); err != nil {
			t.Error(err)
		}
	})

	t.Run("previews the uploaded image", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/")
		if err := page.Locator(`input[type="file"]`).SetInputFiles([]playwright.InputFile{
			{Name: "girl.png", MimeType: "image/png", Buffer: pngBytes(t)},
		}); err != nil {
			t.Fatal(err)
		}
		preview := page.Locator("#image-preview img")
		if err := expect.Locator(preview).ToHaveAttribute("alt", "girl.png"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(preview).ToHaveAttribute("src", regexp.MustCompile(`^/images/[0-9a-f]{32}$`)); err != nil {
			t.Error(err)
		}
	})
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
