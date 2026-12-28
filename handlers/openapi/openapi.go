package openapi

import (
	_ "embed"
	"sync"

	"go.laravel.com/web"
	"gopkg.in/yaml.v3"
)

//go:embed openapi.yaml
var raw []byte

//go:embed public.yaml
var publicRaw []byte

var (
	document       = parsed(raw)
	publicDocument = parsed(publicRaw)
)

func parsed(raw []byte) func() (map[string]any, error) {
	return sync.OnceValues(func() (map[string]any, error) {
		var doc map[string]any
		err := yaml.Unmarshal(raw, &doc)
		return doc, err
	})
}

// JSON serves the document of the staff API, /api/v1.
func JSON(*web.Request) *web.Response { return serve(document()) }

// PublicJSON serves the document of the visitors' API, /api/public/v1.
func PublicJSON(*web.Request) *web.Response { return serve(publicDocument()) }

func serve(doc map[string]any, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(doc)
}

// Spec is the staff API's document as written, for tools that generate from it.
func Spec() []byte { return raw }
