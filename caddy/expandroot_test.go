package caddy

import (
	"net/url"
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/stretchr/testify/assert"
)

func TestExpandDocumentRoot(t *testing.T) {
	for name, tc := range map[string]struct {
		root  string
		value any
		want  string
	}{
		"string":                {"/srv/tenants/{v}", "a", "/srv/tenants/a"},
		"dot-dot":               {"/srv/tenants/{v}", "..", ""},
		"bytes":                 {"/srv/tenants/{v}", []byte("../private"), ""},
		"URL":                   {"/srv/tenants/{v}", &url.URL{Scheme: "spiffe", Host: "example.com", Path: "/../../private"}, ""},
		"leading whole path":    {"{v}/public", "../app", "../app/public"},
		"leading climbs":        {"{v}/public", "/srv/../private", ""},
		"repeated leading":      {"{v}/sub/{v}", "../..", ""},
		"unknown stays literal": {"/srv/tenants/{nope}", "a", "/srv/tenants/{nope}"},
		"env is trusted":        {"/srv/{env.FRANKENPHP_EXPAND_TEST}/x", nil, "/srv/../x"},
		"dot in middle value":   {"/srv/tenants/{v}", ".", ""},
		"dots inside a name":    {"/srv/tenants/{v}", "a..b", "/srv/tenants/a..b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("FRANKENPHP_EXPAND_TEST", "..")
			repl := caddy.NewReplacer()
			repl.Set("v", tc.value)
			got, err := (&FrankenPHPModule{Root: tc.root}).expandDocumentRoot(repl)
			if tc.want == "" {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
