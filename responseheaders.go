package frankenphp

// internCanonicalHeaderKey returns the static canonical string if b already
// matches a common HTTP response header name in canonical MIME casing.
// Go compiles switch string(b) on a []byte without allocating.
func internCanonicalHeaderKey(b []byte) (string, bool) {
	if len(b) < 4 || len(b) > 22 {
		return "", false
	}
	switch string(b) {
	case "Cache-Control":
		return "Cache-Control", true
	case "Content-Disposition":
		return "Content-Disposition", true
	case "Content-Encoding":
		return "Content-Encoding", true
	case "Content-Length":
		return "Content-Length", true
	case "Content-Type":
		return "Content-Type", true
	case "Date":
		return "Date", true
	case "Etag":
		return "Etag", true
	case "Expires":
		return "Expires", true
	case "Last-Modified":
		return "Last-Modified", true
	case "Location":
		return "Location", true
	case "Pragma":
		return "Pragma", true
	case "Set-Cookie":
		return "Set-Cookie", true
	case "Vary":
		return "Vary", true
	case "Www-Authenticate":
		return "Www-Authenticate", true
	case "X-Content-Type-Options":
		return "X-Content-Type-Options", true
	case "X-Frame-Options":
		return "X-Frame-Options", true
	case "X-Powered-By":
		return "X-Powered-By", true
	case "X-Request-Id":
		return "X-Request-Id", true
	default:
		return "", false
	}
}

// internCommonHeaderKeyFold matches common HTTP response header names
// case-insensitively without allocating, returning the canonical MIME key.
func internCommonHeaderKeyFold(b []byte) (string, bool) {
	if s, ok := internCanonicalHeaderKey(b); ok {
		return s, true
	}

	if len(b) < 4 || len(b) > 22 {
		return "", false
	}

	var buf [22]byte
	upper := true
	for i, c := range b {
		if upper && c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		} else if !upper && c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
		upper = c == '-'
	}

	return internCanonicalHeaderKey(buf[:len(b)])
}

// phpPoweredByValue caches PHP's default "X-Powered-By" header value
// ("PHP/<version>") so it can be interned without allocating per response.
var phpPoweredByValue = "PHP/" + Version().Version

// internCommonHeaderValue returns a static string for frequent exact response
// header values so common headers incur zero heap allocations.
func internCommonHeaderValue(b []byte) (string, bool) {
	if len(b) == len(phpPoweredByValue) && string(b) == phpPoweredByValue {
		return phpPoweredByValue, true
	}
	if len(b) > 36 {
		return "", false
	}
	switch string(b) {
	case "":
		return "", true
	case "nosniff":
		return "nosniff", true
	case "no-cache":
		return "no-cache", true
	case "no-store":
		return "no-store", true
	case "private, no-store":
		return "private, no-store", true
	case "no-cache, private":
		return "no-cache, private", true
	case "no-cache, no-store, must-revalidate":
		return "no-cache, no-store, must-revalidate", true
	case "application/json":
		return "application/json", true
	case "application/json; charset=utf-8":
		return "application/json; charset=utf-8", true
	case "application/json; charset=UTF-8":
		return "application/json; charset=UTF-8", true
	case "text/html; charset=UTF-8":
		return "text/html; charset=UTF-8", true
	case "text/html; charset=utf-8":
		return "text/html; charset=utf-8", true
	case "text/plain; charset=UTF-8":
		return "text/plain; charset=UTF-8", true
	case "text/plain; charset=utf-8":
		return "text/plain; charset=utf-8", true
	default:
		return "", false
	}
}
