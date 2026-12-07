package openapi

import (
	_ "embed"
	"sync"

	"go.laravel.com/web"
	"gopkg.in/yaml.v3"
)

//go:embed openapi.yaml
var raw []byte

var (
	once sync.Once
	doc  map[string]any
	err  error
)

func JSON(r *web.Request) *web.Response {
	once.Do(func() {
		err = yaml.Unmarshal(raw, &doc)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(doc)
}

// Spec is the OpenAPI document as written, for tools that generate from it.
func Spec() []byte { return raw }
