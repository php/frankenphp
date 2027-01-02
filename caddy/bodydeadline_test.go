package caddy_test

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2/caddytest"
	"github.com/stretchr/testify/require"
)

func TestHTTP2WorkerBodyTimeout(t *testing.T) {
	initTestServer(t, caddytest.NewTester(t), `
		{
			admin off
			servers {
				protocols h1 h2c
				timeouts {
					read_body_idle 30s
				}
			}
		}
		http://localhost:`+testPort+` {
			php /worker-read-input.php {
				root ../testdata
				worker worker-read-input.php 1
				request_body_timeout 100ms
			}
			php /read-input.php {
				root ../testdata
				request_body_timeout 1m
			}
		}
	`, "caddyfile")

	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	client := &http.Client{Transport: &http.Transport{Protocols: protocols}, Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	url := "http://localhost:" + testPort

	// The shorter PHP timeout still applies to a stalled stream.
	body, writer := io.Pipe()
	defer func() { _ = writer.Close() }()
	resp, err := client.Post(url+"/worker-read-input.php", "application/octet-stream", body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, 2, resp.ProtoMajor)
	require.Equal(t, http.StatusRequestTimeout, resp.StatusCode)

	// On the next stream Caddy has the tighter deadline and the body is empty.
	resp, err = client.Get(url + "/read-input.php")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "read=0", string(data))
}
