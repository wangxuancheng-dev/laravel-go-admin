package commands

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/console"

	"app/handlers/openapi"
)

func quiet() *console.Console {
	return console.New(strings.NewReader(""), io.Discard, io.Discard)
}

const widgetSpec = `
openapi: 3.0.3
servers: [{ url: /api/v1 }]
paths:
  /widgets:
    get:
      summary: List widgets.
      parameters:
        - $ref: '#/components/parameters/Page'
    post:
      summary: Create a widget
      requestBody: { required: true }
  /widgets/{widget}/parts/{type}:
    delete:
      operationId: widgets.remove-part
      parameters:
        - { in: path, name: widget }
        - { in: path, name: type }
components:
  parameters:
    Page: { in: query, name: page }
`

// buildClient writes source into a module of its own with check as a test, and
// runs it, so what's generated is known to compile and to talk to a server.
func buildClient(t *testing.T, source []byte, check string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":         "module sdkcheck\n\ngo 1.27\n",
		"client.go":      string(source),
		"client_test.go": check,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, out, source)
	}
}

func TestGeneratedGoClientCallsTheAPI(t *testing.T) {
	source, err := GenerateGoClient([]byte(widgetSpec), "client")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"func (c *Client) GetWidgets(ctx context.Context, query url.Values, out any) error",
		"func (c *Client) PostWidgets(ctx context.Context, body any, out any) error",
		"func (c *Client) WidgetsRemovePart(ctx context.Context, widget string, typeValue string, out any) error",
	} {
		if !strings.Contains(string(source), want) {
			t.Errorf("the client lacks %q", want)
		}
	}

	buildClient(t, source, `package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCalls(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization"))
		if r.Method == "POST" {
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			got = append(got, body["name"])
		}
		if r.URL.EscapedPath() == "/api/v1/widgets/9/parts/a%2Fb" {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		w.Write([]byte(`+"`"+`{"ok":true}`+"`"+`))
	}))
	defer server.Close()

	c := New(server.URL+"/", "tok")
	var out struct{ OK bool }
	if err := c.GetWidgets(context.Background(), url.Values{"page": {"2"}}, &out); err != nil || !out.OK {
		t.Fatalf("list: %v %v", out, err)
	}
	if err := c.PostWidgets(context.Background(), map[string]string{"name": "bolt"}, nil); err != nil {
		t.Fatal(err)
	}
	err := c.WidgetsRemovePart(context.Background(), "9", "a/b", nil)
	if e, ok := err.(*Error); !ok || e.Status != 410 {
		t.Fatalf("err = %v", err)
	}

	want := []string{"GET /api/v1/widgets?page=2 Bearer tok", "POST /api/v1/widgets Bearer tok", "bolt", "DELETE /api/v1/widgets/9/parts/a%2Fb Bearer tok"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d = %q, want %q", i, got[i], want[i])
		}
	}
}
`)
}

func TestTheAppsOwnSpecGeneratesAClientThatCompiles(t *testing.T) {
	source, err := GenerateGoClient(openapi.Spec(), "client")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func (c *Client) PostTokens(", "func (c *Client) DeleteTokensByToken(ctx context.Context, token string, out any) error"} {
		if !strings.Contains(string(source), want) {
			t.Errorf("the client lacks %q", want)
		}
	}

	buildClient(t, source, "package client\n")
}

func TestSDKCommandWritesTheClient(t *testing.T) {
	out := filepath.Join(t.TempDir(), "sdk")
	sdk := &OpenAPISDK{out: out, pkg: "apiclient", generator: "go"}

	if err := sdk.Run(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}

	written, err := os.ReadFile(filepath.Join(out, "client.go"))
	if err != nil || !strings.Contains(string(written), "package apiclient") {
		t.Fatalf("err = %v, file = %.80s", err, written)
	}
}

func TestSDKCommandNeedsOpenAPIGeneratorForOtherLanguages(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	sdk := &OpenAPISDK{out: t.TempDir(), generator: "python"}

	if err := sdk.Run(t.Context(), quiet()); err == nil || !strings.Contains(err.Error(), "openapi-generator") {
		t.Fatalf("err = %v", err)
	}
}
