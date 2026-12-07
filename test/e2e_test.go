// Package test holds the end-to-end tests: TestMain serves the app with
// app.NewMux and drives it with Chromium through playwright-go. `make test`
// builds the static files into app/static/ and installs Chromium first.
package test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"uuid"

	"github.com/mxschmitt/playwright-go"
	"github.com/ryotaro612/petshop/app"
	"github.com/ryotaro612/petshop/db"
	"github.com/ryotaro612/petshop/project/video/videotest"
	"github.com/ryotaro612/petshop/runpod"
)

var (
	baseURL string
	// videoJobs are the inputs of the video jobs the fake Runpod accepted.
	videoJobs = jobs{inputs: map[string]runpod.VideoInput{}}
	browser   playwright.Browser
	expect    = playwright.NewPlaywrightAssertions()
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
	db, err := db.Open(filepath.Join(dir, "e2e.sqlite"))
	if err != nil {
		return fail("database", err)
	}
	defer db.Close()
	// No Runpod key: the tests must never send paid requests.
	// A fake Runpod answers the balance and accepts video jobs, which stay
	// queued, so the tests never call the real API.
	fakeRunpod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wan-2-5/run":
			var body struct{ Input runpod.VideoInput }
			json.NewDecoder(r.Body).Decode(&body)
			fmt.Fprintf(w, `{"id": "job-%d", "status": "IN_QUEUE"}`, videoJobs.add(body.Input))
		default:
			w.Write([]byte(`{"balanceAmount": 42.18, "billingMode": "PREPAID", "status": "IN_QUEUE"}`))
		}
	}))
	defer fakeRunpod.Close()
	client := runpod.New("test-key", fakeRunpod.Client())
	client.BaseURL = fakeRunpod.URL
	client.PublicURL = fakeRunpod.URL
	// TestMain has no t.Context(); the server lives until run returns.
	sut := httptest.NewServer(app.NewMux(client, videotest.NewUploader("https://r2.example"), db, slog.New(slog.DiscardHandler), "rembg", filepath.Join(dir, "frames")))
	defer sut.Close()
	baseURL = sut.URL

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

// navEntry is the sidebar link that leads to href.
func navEntry(page playwright.Page, href string) playwright.Locator {
	// Playwright's CSS also matches inside shadow DOM, so name the Carbon
	// element; a bare [href] would match its inner <a> too.
	return page.Locator(`cds-side-nav-link[href="` + href + `"]`)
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
			{path: "/", active: "/", inactive: "/balance"},
			{path: "/projects/new", active: "/", inactive: "/balance"},
			{path: "/balance", active: "/balance", inactive: "/"},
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
		if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Balance"}).Click(); err != nil {
			t.Fatal(err)
		}
		heading := page.GetByRole("heading", playwright.PageGetByRoleOptions{Level: playwright.Int(1)})
		if err := expect.Locator(heading).ToHaveText("Balance"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Page(page).ToHaveTitle("Balance | Petshop"); err != nil {
			t.Error(err)
		}
		if err := expect.Page(page).ToHaveURL(base + "/balance"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/balance")).ToHaveAttribute("active", anyValue); err != nil {
			t.Error(err)
		}
		if kept, err := page.Evaluate("window.notReloaded === true"); err != nil || kept != true {
			t.Errorf("the page was reloaded (marker = %v, err = %v)", kept, err)
		}

		if _, err := page.GoBack(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(heading).ToHaveText("Projects"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/")).ToHaveAttribute("active", anyValue); err != nil {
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

func TestBalance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		open func(t *testing.T, page playwright.Page, base string)
	}{
		{name: "loads on first visit", open: func(t *testing.T, page playwright.Page, base string) {
			goTo(t, page, base+"/balance")
		}},
		{name: "loads after navigating from the sidebar", open: func(t *testing.T, page playwright.Page, base string) {
			goTo(t, page, base+"/")
			if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Balance"}).Click(); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			page, base := newPage(t)
			tt.open(t, page, base)
			// The fake Runpod in TestMain answers $42.18.
			if err := expect.Locator(page.Locator("#balance")).ToContainText("$42.18"); err != nil {
				t.Error(err)
			}
		})
	}
}

// newProject creates a project named name through the New project button and
// step 1's form, and returns the page showing it.
func newProject(t *testing.T, name string) (playwright.Page, string) {
	t.Helper()
	page, base := newPage(t)
	goTo(t, page, base+"/")
	// Carbon's button keeps its link in shadow DOM, so find the element itself.
	if err := page.Locator(`cds-button[href="/projects/new"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByLabel("Project name").Fill(name); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Page(page).ToHaveURL(regexp.MustCompile(`/projects/[0-9a-f-]{36}$`)); err != nil {
		t.Fatal(err)
	}
	return page, base
}

// tile is the tile of the project named name on the projects page.
func tile(page playwright.Page, name string) playwright.Locator {
	return page.Locator(".project-tile").Filter(playwright.LocatorFilterOptions{HasText: name})
}

// uniqueName names a project after its test plus a random suffix, because the
// tests share one database, also across runs with -count.
func uniqueName(t *testing.T, prefix string) string {
	return prefix + " " + t.Name() + " " + uuid.NewV4().String()[:8]
}

func TestProjects(t *testing.T) {
	t.Parallel()

	t.Run("creates a project and lists it as a tile", func(t *testing.T) {
		t.Parallel()
		name := uniqueName(t, "e2e create")
		page, _ := newProject(t, name)
		if err := expect.Page(page).ToHaveTitle(name + " | Petshop"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(page.Locator(`cds-progress-step[state="current"]`)).ToHaveAttribute("label", "Name"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(navEntry(page, "/")).ToHaveAttribute("active", anyValue); err != nil {
			t.Error(err)
		}
		if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Projects"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(tile(page, name)).ToBeVisible(); err != nil {
			t.Error(err)
		}
	})

	t.Run("opens a project from its tile", func(t *testing.T) {
		t.Parallel()
		name := uniqueName(t, "e2e open")
		page, base := newProject(t, name)
		url := page.URL()
		goTo(t, page, base+"/")
		if err := tile(page, name).GetByRole("link").Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Page(page).ToHaveURL(url); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(page.GetByLabel("Project name")).ToHaveValue(name); err != nil {
			t.Error(err)
		}
	})

	t.Run("filters the tiles by name", func(t *testing.T) {
		t.Parallel()
		name := uniqueName(t, "e2e filter")
		page, base := newProject(t, name)
		goTo(t, page, base+"/")
		search := page.GetByLabel("Search projects by name")
		if err := search.Fill("no project is called this"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(tile(page, name)).ToHaveCount(0); err != nil {
			t.Error(err)
		}
		if err := search.Fill("e2e filter"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(tile(page, name)).ToBeVisible(); err != nil {
			t.Error(err)
		}
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		t.Parallel()
		page, base := newPage(t)
		goTo(t, page, base+"/projects/new")
		// The field is left empty: the browser's own check is off, so the
		// server's message shows in the field's Carbon invalid state.
		if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Save"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(page.Locator("cds-text-input#project-name")).ToHaveAttribute("invalid", ""); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(page.GetByText("Enter a name.")).ToBeVisible(); err != nil {
			t.Error(err)
		}
		if err := expect.Page(page).ToHaveURL(base + "/projects/new"); err != nil {
			t.Error(err)
		}
	})

	t.Run("renames a project", func(t *testing.T) {
		t.Parallel()
		page, _ := newProject(t, uniqueName(t, "e2e rename before"))
		renamed := uniqueName(t, "e2e rename after")
		if err := page.GetByLabel("Project name").Fill(renamed); err != nil {
			t.Fatal(err)
		}
		if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Save"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Page(page).ToHaveTitle(renamed + " | Petshop"); err != nil {
			t.Error(err)
		}
		// Carbon's inline loading says "Saved" in the button's place, then the button returns.
		if err := expect.Locator(page.Locator("#project-name-form cds-inline-loading")).ToHaveText("Saved"); err != nil {
			t.Error(err)
		}
		if err := expect.Locator(page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Save"})).ToBeVisible(); err != nil {
			t.Error(err)
		}
	})

	t.Run("deletes a project after confirming", func(t *testing.T) {
		t.Parallel()
		name := uniqueName(t, "e2e delete")
		page, base := newProject(t, name)
		goTo(t, page, base+"/")
		if err := tile(page, name).GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Options"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := page.GetByRole("menuitem", playwright.PageGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
			t.Fatal(err)
		}
		if err := page.Locator("#delete-modal cds-modal-footer-button[kind=danger]").Click(); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(tile(page, name)).ToHaveCount(0); err != nil {
			t.Error(err)
		}
		goTo(t, page, base+"/")
		if err := expect.Locator(page.Locator("#projects")).Not().ToContainText("Loading"); err != nil {
			t.Fatal(err)
		}
		if err := expect.Locator(tile(page, name)).ToHaveCount(0); err != nil {
			t.Error(err)
		}
	})
}

// TestImageStep covers what needs a browser in step 2: Datastar posting the
// file in a multipart form, the draft image loading, and the list updating.
func TestImageStep(t *testing.T) {
	t.Parallel()
	page, _ := newProject(t, uniqueName(t, "e2e image"))
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Image"}).Click(); err != nil {
		t.Fatal(err)
	}
	// Choosing an edit before a file posts nothing; choosing the file then
	// previews it with the edit, through Carbon's uploader and checkbox.
	if err := page.GetByText("Add chroma key background").Click(); err != nil {
		t.Fatal(err)
	}
	chooser, err := page.ExpectFileChooser(func() error {
		return page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Add image"}).Click()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := chooser.SetFiles([]playwright.InputFile{{Name: "dot.png", MimeType: "image/png", Buffer: transparentPNG(t)}}); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#image-draft")).ToContainText("Key color"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#image-draft").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#project-images .image-tile")).ToHaveCount(1); err != nil {
		t.Error(err)
	}
	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Use for the video"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#project-images")).ToContainText("Selected for the video"); err != nil {
		t.Error(err)
	}
	// The menu's Download saves the image under its own name.
	options := page.Locator("#project-images .image-tile").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Options"})
	if err := options.Click(); err != nil {
		t.Fatal(err)
	}
	saved, err := page.ExpectDownload(func() error {
		return page.GetByRole("menuitem", playwright.PageGetByRoleOptions{Name: "Download"}).Click()
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := saved.SuggestedFilename(), "dot.png"; got != want {
		t.Errorf("Download in an image tile's menu saved %q, want %q", got, want)
	}
	// Delete asks first in the danger modal, which closes once the image is gone.
	if err := options.Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByRole("menuitem", playwright.PageGetByRoleOptions{Name: "Delete"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#project-images .image-tile")).ToHaveCount(1); err != nil {
		t.Error(err)
	}
	if err := page.Locator("#delete-modal cds-modal-footer-button[kind=danger]").Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#project-images .image-tile")).ToHaveCount(0); err != nil {
		t.Error(err)
	}
	if err := expect.Locator(page.Locator("#delete-modal")).Not().ToHaveAttribute("open", ""); err != nil {
		t.Error(err)
	}
	// The progress indicator's completed steps open their pages.
	if err := page.Locator(`cds-progress-step[label="Name"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator(`cds-progress-step[state="current"]`)).ToHaveAttribute("label", "Name"); err != nil {
		t.Error(err)
	}
}

// transparentPNG is a 2x2 fully transparent PNG.
func transparentPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestSaveWaitsForEdits checks that Save and the edits are disabled, and the
// preview covered by a loading indicator, while new edits run, so the draft they replace cannot be saved and one preview
// runs at a time, and that the edit still reaches the server.
func TestSaveWaitsForEdits(t *testing.T) {
	t.Parallel()
	page, _ := newProject(t, uniqueName(t, "e2e busy"))
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Image"}).Click(); err != nil {
		t.Fatal(err)
	}
	chooser, err := page.ExpectFileChooser(func() error {
		return page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Add image"}).Click()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := chooser.SetFiles([]playwright.InputFile{{Name: "dot.png", MimeType: "image/png", Buffer: transparentPNG(t)}}); err != nil {
		t.Fatal(err)
	}
	save := page.Locator(`#image-draft cds-button[kind="primary"]`)
	if err := expect.Locator(save).Not().ToHaveAttribute("disabled", ""); err != nil {
		t.Fatal(err)
	}
	// Hold the next preview, so the edits stay running while Save is checked.
	release := make(chan struct{})
	if err := page.Route("**/images/draft", func(r playwright.Route) {
		<-release
		r.Continue()
	}); err != nil {
		t.Fatal(err)
	}

	if err := page.GetByText("Add chroma key background").Click(); err != nil {
		t.Fatal(err)
	}

	if err := expect.Locator(save).ToHaveAttribute("disabled", ""); err != nil {
		t.Errorf("Save while the edits run: %v", err)
	}
	if err := expect.Locator(page.Locator("cds-checkbox#image-transparent")).ToHaveAttribute("readonly", ""); err != nil {
		t.Errorf("Remove background while the edits run: %v", err)
	}
	if err := expect.Locator(page.Locator("#image-draft cds-loading")).ToBeVisible(); err != nil {
		t.Errorf("loading indicator while the edits run: %v", err)
	}
	close(release)
	if err := expect.Locator(save).Not().ToHaveAttribute("disabled", ""); err != nil {
		t.Errorf("Save after the edits: %v", err)
	}
	if err := expect.Locator(page.Locator("#image-draft")).ToContainText("Key color"); err != nil {
		t.Errorf("preview after ticking the fill: %v", err)
	}
	if err := expect.Locator(page.Locator("#image-draft cds-loading")).ToBeHidden(); err != nil {
		t.Errorf("loading indicator after the edits: %v", err)
	}
}

// TestRemoveFileDiscardsPreview checks that removing the chosen file also
// discards the preview made from it, so it cannot be saved.
func TestRemoveFileDiscardsPreview(t *testing.T) {
	t.Parallel()
	page, _ := newProject(t, uniqueName(t, "e2e remove"))
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Image"}).Click(); err != nil {
		t.Fatal(err)
	}
	chooser, err := page.ExpectFileChooser(func() error {
		return page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Add image"}).Click()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := chooser.SetFiles([]playwright.InputFile{{Name: "dot.png", MimeType: "image/png", Buffer: transparentPNG(t)}}); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#image-draft img")).ToHaveCount(1); err != nil {
		t.Fatal(err)
	}

	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Remove the image"}).Click(); err != nil {
		t.Fatal(err)
	}

	if err := expect.Locator(page.Locator("#image-draft img")).ToHaveCount(0); err != nil {
		t.Errorf("preview after removing the file: %v", err)
	}
	if err := expect.Locator(page.Locator(`#image-draft cds-button[kind="primary"]`)).ToHaveAttribute("disabled", ""); err != nil {
		t.Errorf("Save after removing the file: %v", err)
	}
}

// jobs records the fake Runpod's video jobs by prompt, since the tests run
// in parallel against one server.
type jobs struct {
	mu     sync.Mutex
	inputs map[string]runpod.VideoInput
	count  int
}

// add records in and returns a number for its job id, unique on the server.
func (j *jobs) add(in runpod.VideoInput) int {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.inputs[in.Prompt] = in
	j.count++
	return j.count
}

// sent returns the job sent with prompt, and false if none was.
func (j *jobs) sent(prompt string) (runpod.VideoInput, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	in, ok := j.inputs[prompt]
	return in, ok
}

// selectedImage starts a project and saves and selects an image in step 2,
// leaving the page on step 2.
func selectedImage(t *testing.T, name string) playwright.Page {
	t.Helper()
	page, _ := newProject(t, name)
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Image"}).Click(); err != nil {
		t.Fatal(err)
	}
	chooser, err := page.ExpectFileChooser(func() error {
		return page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Add image"}).Click()
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := chooser.SetFiles([]playwright.InputFile{{Name: "dot.png", MimeType: "image/png", Buffer: transparentPNG(t)}}); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#image-draft img")).ToBeVisible(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator("#image-draft").GetByRole("button", playwright.LocatorGetByRoleOptions{Name: "Save"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Use for the video"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := expect.Locator(page.Locator("#project-images")).ToContainText("Selected for the video"); err != nil {
		t.Fatal(err)
	}
	return page
}

// TestVideoStep covers what needs a browser in step 3: Carbon's textarea,
// radio buttons and text input joining the form Datastar posts, and a
// tile's tabs showing what the video was made with.
func TestVideoStep(t *testing.T) {
	t.Parallel()
	page := selectedImage(t, uniqueName(t, "e2e video"))
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Video"}).Click(); err != nil {
		t.Fatal(err)
	}
	prompt := "She waves " + uuid.NewV4().String()[:8]
	if err := page.GetByLabel("Prompt", playwright.PageGetByLabelOptions{Exact: playwright.Bool(true)}).Fill(prompt); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByText("1080p").Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByLabel("Seed (optional)").Fill("42"); err != nil {
		t.Fatal(err)
	}
	if err := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Generate"}).Click(); err != nil {
		t.Fatal(err)
	}
	tile := page.Locator(".video-tile").Filter(playwright.LocatorFilterOptions{HasText: prompt})
	if err := tile.Locator("cds-tab", playwright.LocatorLocatorOptions{HasText: "Properties"}).Click(); err != nil {
		t.Fatal(err)
	}
	properties := tile.Locator("[id$='-panel-properties']")
	for _, want := range []string{"1080p", "42"} {
		if err := expect.Locator(properties).ToContainText(want); err != nil {
			t.Error(err)
		}
	}
	if in, ok := videoJobs.sent(prompt); !ok || in.Resolution != "1080p" || in.Seed != 42 {
		t.Errorf("Generate sent %+v, %v; want the prompt at 1080p with seed 42", in, ok)
	}
}

// TestGenerateKeepsOtherVideos covers a change to the list leaving the other
// tiles alone: Carbon keeps a tile's chosen tab in the browser, so replacing
// a tile would hide its video.
func TestGenerateKeepsOtherVideos(t *testing.T) {
	t.Parallel()
	page := selectedImage(t, uniqueName(t, "e2e videos"))
	if err := page.GetByRole("link", playwright.PageGetByRoleOptions{Name: "Next: Video"}).Click(); err != nil {
		t.Fatal(err)
	}
	// The form's field, since a tile's Prompt panel is labeled "Prompt" too.
	field := page.Locator("form").GetByLabel("Prompt", playwright.LocatorGetByLabelOptions{Exact: playwright.Bool(true)})
	generate := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "Generate"})
	suffix := uuid.NewV4().String()[:8]
	first := page.Locator(".video-tile").Filter(playwright.LocatorFilterOptions{HasText: "She waves " + suffix})
	second := page.Locator(".video-tile").Filter(playwright.LocatorFilterOptions{HasText: "She bows " + suffix})
	if err := field.Fill("She waves " + suffix); err != nil {
		t.Fatal(err)
	}
	if err := generate.Click(); err != nil {
		t.Fatal(err)
	}
	if err := first.Locator("cds-tab", playwright.LocatorLocatorOptions{HasText: "Prompt"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := field.Fill("She bows " + suffix); err != nil {
		t.Fatal(err)
	}

	if err := generate.Click(); err != nil {
		t.Fatal(err)
	}

	if err := expect.Locator(second.Locator("[id$='-panel-video']")).ToBeVisible(); err != nil {
		t.Errorf("the new video's tile: %v", err)
	}
	if err := expect.Locator(first.Locator("[id$='-panel-prompt']")).ToBeVisible(); err != nil {
		t.Errorf("the earlier tile's chosen tab after Generate: %v", err)
	}
}
