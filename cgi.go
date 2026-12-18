package frankenphp

// #cgo nocallback frankenphp_register_server_vars
// #cgo nocallback frankenphp_register_server_vars_by_value
// #cgo nocallback frankenphp_register_variable_safe_ex
// #cgo nocallback frankenphp_register_known_variable
// #cgo nocallback frankenphp_init_persistent_string
// #cgo nocallback frankenphp_add_to_prepared_env
// #cgo noescape frankenphp_register_server_vars
// #cgo noescape frankenphp_register_server_vars_by_value
// #cgo noescape frankenphp_register_variable_safe_ex
// #cgo noescape frankenphp_register_known_variable
// #cgo noescape frankenphp_init_persistent_string
// #cgo noescape frankenphp_add_to_prepared_env
// #include "frankenphp.h"
// #include <php_variables.h>
import "C"
import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
	"unsafe"

	"github.com/dunglas/frankenphp/internal/phpheaders"
)

// computeKnownVariables returns a set of CGI environment variables for the request.
//
// TODO: handle this case https://github.com/caddyserver/caddy/issues/3718
// Inspired by https://github.com/caddyserver/caddy/blob/master/modules/caddyhttp/reverseproxy/fastcgi/fastcgi.go
func joinHeaderValues(val []string) string {
	switch len(val) {
	case 0:
		return ""
	case 1:
		return val[0]
	default:
		return strings.Join(val, ", ")
	}
}

// addKnownVariablesAndHeadersToServer prepares $_SERVER variables and request
// headers. When all values fit in the thread's C scratch arena (the common
// path), it returns the C-allocated struct pointer so the C caller registers
// them directly without a nested Go->C CGO call. On scratch overflow, it
// registers via the fallback path and returns nil.
func addKnownVariablesAndHeadersToServer(thread *phpThread, fc *frankenPHPContext, trackVarsArray *C.zval) *C.frankenphp_server_vars {
	request := fc.request
	ip, port := splitRemoteAddr(request.RemoteAddr)

	var rs, https, sslProtocol *C.zend_string
	var sslCipher string

	if request.TLS == nil {
		rs = C.frankenphp_strings.httpLowercase
		https = C.frankenphp_strings.empty
		sslProtocol = C.frankenphp_strings.empty
		sslCipher = ""
	} else {
		rs = C.frankenphp_strings.httpsLowercase
		https = C.frankenphp_strings.on

		// and pass the protocol details in a manner compatible with Apache's mod_ssl
		// (which is why these have an SSL_ prefix and not TLS_).
		sslProtocol = tlsProtocol(request.TLS.Version)

		if request.TLS.CipherSuite != 0 {
			sslCipher = tls.CipherSuiteName(request.TLS.CipherSuite)
		}
	}

	var reqHost, reqPort string
	// Avoid allocating a net.AddrError for hosts without a port.
	if strings.Contains(request.Host, ":") {
		reqHost, reqPort, _ = net.SplitHostPort(request.Host)
	}

	if reqHost == "" {
		reqHost = request.Host
	}

	if reqPort == "" {
		// compliance with the CGI specification requires that
		// the SERVER_PORT variable MUST be set to the TCP/IP port number on which this request is received from the client
		// even if the port is the default port for the scheme and could otherwise be omitted from a URI.
		// https://tools.ietf.org/html/rfc3875#section-4.1.15
		switch rs {
		case C.frankenphp_strings.httpsLowercase:
			reqPort = "443"
		case C.frankenphp_strings.httpLowercase:
			reqPort = "80"
		}
	}

	serverPort := reqPort

	// IP of the interface that accepted the connection, absent for Unix sockets
	var serverAddr string
	switch addr := fc.ctx.Value(http.LocalAddrContextKey).(type) {
	case *net.TCPAddr:
		serverAddr = addr.IP.String()
	case *net.UDPAddr:
		serverAddr = addr.IP.String()
	}

	var serverPortInterned *C.zend_string
	switch serverPort {
	case "80":
		serverPortInterned = C.frankenphp_strings.port80
	case "443":
		serverPortInterned = C.frankenphp_strings.port443
	}

	var serverProtoInterned *C.zend_string
	switch request.Proto {
	case "HTTP/1.1":
		serverProtoInterned = C.frankenphp_strings.http11
	case "HTTP/2.0":
		serverProtoInterned = C.frankenphp_strings.http20
	case "HTTP/1.0":
		serverProtoInterned = C.frankenphp_strings.http10
	case "HTTP/3.0":
		serverProtoInterned = C.frankenphp_strings.http30
	}

	phpSelf := fc.scriptName

	// PATH_TRANSLATED is only defined if PATH_INFO is, see http://www.oreilly.com/openbook/cgi/ch02_04.html
	var pathTranslated string
	if fc.pathInfo != "" {
		phpSelf += fc.pathInfo
		pathTranslated = sanitizedPathJoin(fc.documentRoot, fc.pathInfo)
	}

	// Batch request headers into per-thread C memory so all $_SERVER variables
	// are registered in a single CGO call. Oversized headers that do not fit in
	// the scratch arena fall back to individual registration calls below.
	savedScratchUsed := thread.scratch.used
	var (
		contentLength string
		knownSlice    []C.frankenphp_known_header
		uncommonSlice []C.frankenphp_uncommon_header
		nKnown        int
		nUncommon     int
		overflowCount int
	)

	if nHeaders := len(request.Header); nHeaders > 0 {
		knownSlice = thread.scratch.ensureKnownHeaders(nHeaders)
		for field, val := range request.Header {
			// HTTP_HOST comes from request.Host: over HTTP/2, net/http keeps a "host" field distinct from :authority
			if field == "Host" {
				continue
			}
			if field == "Content-Length" && len(val) > 0 {
				contentLength = val[0]
			}

			v := joinHeaderValues(val)
			if k := commonHeaders[field]; k != nil {
				if knownSlice != nil {
					if cVal := thread.copyScratchBytes(v); cVal != nil {
						knownSlice[nKnown] = C.frankenphp_known_header{
							key:     k,
							val:     cVal,
							val_len: C.size_t(len(v)),
						}
						nKnown++
						continue
					}
				}
				overflowCount++
				continue
			}

			if uncommonSlice == nil {
				uncommonSlice = thread.scratch.ensureUncommonHeaders(nHeaders)
			}
			if uncommonSlice != nil {
				k, direct := phpheaders.UncommonHeaderKey(field)
				// k is already NUL-terminated by phpheaders.UncommonHeaderKey.
				cKey := thread.copyScratchBytes(k)
				cVal := thread.copyScratchBytes(v)
				if cKey != nil && cVal != nil {
					uncommonSlice[nUncommon] = C.frankenphp_uncommon_header{
						key:     cKey,
						key_len: C.size_t(len(k) - 1),
						val:     cVal,
						val_len: C.size_t(len(v)),
						direct:  C.bool(direct),
					}
					nUncommon++
					continue
				}
			}
			overflowCount++
		}
	}

	var knownPtr *C.frankenphp_known_header
	if nKnown > 0 {
		knownPtr = thread.scratch.knownHeaders
	}
	var uncommonPtr *C.frankenphp_uncommon_header
	if nUncommon > 0 {
		uncommonPtr = thread.scratch.uncommonHeaders
	}

	// Populate frankenphp_server_vars in C memory (with CGI strings copied into
	// the per-thread scratch arena) so the CGO call passes two 8-byte C pointers
	// instead of copying a 352-byte struct by value and reflection-checking 21 Go pointers.
	if sv := thread.scratch.ensureServerVars(); sv != nil {
		copyField := func(s string) (*C.char, bool) {
			if s == "" {
				return nil, true
			}
			p := thread.copyScratchBytes(s)
			return p, p != nil
		}

		cIP, ok1 := copyField(ip)
		cPort, ok2 := copyField(port)
		cDocRoot, ok3 := copyField(fc.documentRoot)
		cPathInfo, ok4 := copyField(fc.pathInfo)
		cPathTrans, ok5 := copyField(pathTranslated)
		cPHPSelf, ok6 := copyField(phpSelf)
		cDocURI, ok7 := copyField(fc.docURI)
		cScriptFile, ok8 := copyField(fc.scriptFilename)
		cScriptName, ok9 := copyField(fc.scriptName)
		cServerName, ok10 := copyField(reqHost)
		cServerPort, ok11 := copyField(serverPort)
		cServerAddr, ok12 := copyField(serverAddr)
		cContentLen, ok13 := copyField(contentLength)
		cServerProto, ok14 := copyField(request.Proto)
		cHTTPHost, ok15 := copyField(request.Host)
		cReqURI, ok16 := copyField(fc.requestURI)
		cSSLCipher, ok17 := copyField(sslCipher)

		if ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8 && ok9 &&
			ok10 && ok11 && ok12 && ok13 && ok14 && ok15 && ok16 && ok17 {
			*sv = C.frankenphp_server_vars{
				total_num_vars:           C.size_t(29 + len(request.Header) + len(fc.env) + lengthOfEnv),
				remote_addr:              cIP,
				remote_addr_len:          C.size_t(len(ip)),
				remote_host:              cIP,
				remote_host_len:          C.size_t(len(ip)),
				remote_port:              cPort,
				remote_port_len:          C.size_t(len(port)),
				document_root:            cDocRoot,
				document_root_len:        C.size_t(len(fc.documentRoot)),
				path_info:                cPathInfo,
				path_info_len:            C.size_t(len(fc.pathInfo)),
				path_translated:          cPathTrans,
				path_translated_len:      C.size_t(len(pathTranslated)),
				php_self:                 cPHPSelf,
				php_self_len:             C.size_t(len(phpSelf)),
				document_uri:             cDocURI,
				document_uri_len:         C.size_t(len(fc.docURI)),
				script_filename:          cScriptFile,
				script_filename_len:      C.size_t(len(fc.scriptFilename)),
				script_name:              cScriptName,
				script_name_len:          C.size_t(len(fc.scriptName)),
				server_name:              cServerName,
				server_name_len:          C.size_t(len(reqHost)),
				server_port:              cServerPort,
				server_port_len:          C.size_t(len(serverPort)),
				server_addr:              cServerAddr,
				server_addr_len:          C.size_t(len(serverAddr)),
				content_length:           cContentLen,
				content_length_len:       C.size_t(len(contentLength)),
				server_protocol:          cServerProto,
				server_protocol_len:      C.size_t(len(request.Proto)),
				http_host:                cHTTPHost,
				http_host_len:            C.size_t(len(request.Host)),
				request_uri:              cReqURI,
				request_uri_len:          C.size_t(len(fc.requestURI)),
				ssl_cipher:               cSSLCipher,
				ssl_cipher_len:           C.size_t(len(sslCipher)),
				request_scheme:           rs,
				ssl_protocol:             sslProtocol,
				https:                    https,
				server_protocol_interned: serverProtoInterned,
				server_port_interned:     serverPortInterned,
				known_headers:            knownPtr,
				known_headers_len:        C.size_t(nKnown),
				uncommon_headers:         uncommonPtr,
				uncommon_headers_len:     C.size_t(nUncommon),
			}
			if overflowCount == 0 {
				// Let the C caller invoke frankenphp_register_server_vars
				// directly without a nested Go->C CGO call; scratch memory
				// is reclaimed at request end.
				return sv
			}
			C.frankenphp_register_server_vars(trackVarsArray, sv)
			// PHP has copied all header values into zend_strings; reclaim the scratch space.
			thread.scratch.used = savedScratchUsed
			addHeadersToServer(request, trackVarsArray)
			return nil
		}
	}

	vars := C.frankenphp_server_vars{
		// approximate total length to avoid array re-hashing:
		// 29 CGI vars + headers + environment
		total_num_vars: C.size_t(29 + len(request.Header) + len(fc.env) + lengthOfEnv),

		// CGI vars with variable values
		remote_addr:         toUnsafeChar(ip),
		remote_addr_len:     C.size_t(len(ip)),
		remote_host:         toUnsafeChar(ip),
		remote_host_len:     C.size_t(len(ip)),
		remote_port:         toUnsafeChar(port),
		remote_port_len:     C.size_t(len(port)),
		document_root:       toUnsafeChar(fc.documentRoot),
		document_root_len:   C.size_t(len(fc.documentRoot)),
		path_info:           toUnsafeChar(fc.pathInfo),
		path_info_len:       C.size_t(len(fc.pathInfo)),
		path_translated:     toUnsafeChar(pathTranslated),
		path_translated_len: C.size_t(len(pathTranslated)),
		php_self:            toUnsafeChar(phpSelf),
		php_self_len:        C.size_t(len(phpSelf)),
		document_uri:        toUnsafeChar(fc.docURI),
		document_uri_len:    C.size_t(len(fc.docURI)),
		script_filename:     toUnsafeChar(fc.scriptFilename),
		script_filename_len: C.size_t(len(fc.scriptFilename)),
		script_name:         toUnsafeChar(fc.scriptName),
		script_name_len:     C.size_t(len(fc.scriptName)),
		server_name:         toUnsafeChar(reqHost),
		server_name_len:     C.size_t(len(reqHost)),
		server_port:         toUnsafeChar(serverPort),
		server_port_len:     C.size_t(len(serverPort)),
		server_addr:         toUnsafeChar(serverAddr),
		server_addr_len:     C.size_t(len(serverAddr)),
		content_length:      toUnsafeChar(contentLength),
		content_length_len:  C.size_t(len(contentLength)),
		server_protocol:     toUnsafeChar(request.Proto),
		server_protocol_len: C.size_t(len(request.Proto)),
		http_host:           toUnsafeChar(request.Host),
		http_host_len:       C.size_t(len(request.Host)),
		request_uri:         toUnsafeChar(fc.requestURI),
		request_uri_len:     C.size_t(len(fc.requestURI)),
		ssl_cipher:          toUnsafeChar(sslCipher),
		ssl_cipher_len:      C.size_t(len(sslCipher)),

		// CGI vars with known values
		request_scheme:           rs,          // "http" or "https"
		ssl_protocol:             sslProtocol, // values from tlsProtocol
		https:                    https,       // "on" or empty
		server_protocol_interned: serverProtoInterned,
		server_port_interned:     serverPortInterned,

		// Batched request headers
		known_headers:        knownPtr,
		known_headers_len:    C.size_t(nKnown),
		uncommon_headers:     uncommonPtr,
		uncommon_headers_len: C.size_t(nUncommon),
	}
	C.frankenphp_register_server_vars_by_value(trackVarsArray, vars)

	// PHP has copied all header values into zend_strings; reclaim the scratch space.
	thread.scratch.used = savedScratchUsed

	if overflowCount > 0 {
		addHeadersToServer(request, trackVarsArray)
	}
	return nil
}

func addHeadersToServer(request *http.Request, trackVarsArray *C.zval) {
	for field, val := range request.Header {
		// HTTP_HOST comes from request.Host: over HTTP/2, net/http keeps a "host" field distinct from :authority
		if field == "Host" {
			continue
		}

		v := joinHeaderValues(val)
		if k := commonHeaders[field]; k != nil {
			C.frankenphp_register_known_variable(k, toUnsafeChar(v), C.size_t(len(v)), trackVarsArray)
			continue
		}

		k, direct := phpheaders.UncommonHeaderKey(field)
		C.frankenphp_register_variable_safe_ex(toUnsafeChar(k), C.size_t(len(k)-1), C.bool(direct), toUnsafeChar(v), C.size_t(len(v)), trackVarsArray)
	}
}

// registerPreparedEnv exposes fc.env and fc.server.env to getenv() before any PHP code runs.
func registerPreparedEnv(fc *frankenPHPContext, preparedEnvLen int) {
	for k, v := range fc.server.env {
		C.frankenphp_add_to_prepared_env(toUnsafeChar(k), C.size_t(len(k)-1), toUnsafeChar(v), C.size_t(len(v)), C.size_t(preparedEnvLen))
	}
	for k, v := range fc.env {
		C.frankenphp_add_to_prepared_env(toUnsafeChar(k), C.size_t(len(k)-1), toUnsafeChar(v), C.size_t(len(v)), C.size_t(preparedEnvLen))
	}
}

//export go_register_server_variables
func go_register_server_variables(threadIndex C.uintptr_t, trackVarsArray *C.zval) (*C.frankenphp_server_vars, C.bool) {
	thread := phpThreads[threadIndex]
	fc := thread.handler.frankenPHPContext()

	if fc.request == nil {
		// go_update_request_info() never ran
		return nil, false
	}

	sv := addKnownVariablesAndHeadersToServer(thread, fc, trackVarsArray)

	return sv, C.bool(len(fc.env) != 0 || len(fc.server.env) != 0)
}

// splitCgiPath splits the request path into SCRIPT_NAME, SCRIPT_FILENAME, PATH_INFO, DOCUMENT_URI
func splitCgiPath(fc *frankenPHPContext) error {
	path := cleanRequestPath(fc.request.URL.Path, runtime.GOOS == "windows")
	splitPath := fc.splitPath

	if splitPath == nil {
		splitPath = []string{".php"}
	}

	pos := splitPos(path, splitPath)
	if pos > -1 {
		fc.docURI = path[:pos]
		fc.pathInfo = path[pos:]
	}

	// If a worker is already assigned explicitly, derive SCRIPT_NAME from its filename
	if fc.worker != nil {
		fc.scriptFilename = fc.worker.fileName
		if rest, ok := strings.CutPrefix(fc.worker.fileName, fc.documentRoot); ok && rest != "" && rest[0] == filepath.Separator {
			fc.scriptName = filepath.ToSlash(rest)
		} else {
			fc.docURI = ""
			fc.pathInfo = ""
		}

		return nil
	}

	// a path no split matches names no script: running it would execute a file the split extensions exclude
	if pos == -1 {
		return ErrInvalidScriptPath
	}

	if runtime.GOOS == "windows" && invalidWindowsScriptPath(path[:pos]) {
		return ErrInvalidScriptPath
	}

	// Strip PATH_INFO from SCRIPT_NAME
	// Ensure the SCRIPT_NAME has a leading slash for compliance with RFC3875
	// Info: https://tools.ietf.org/html/rfc3875#section-4.1.13
	fc.scriptName = ensureLeadingSlash(strings.TrimSuffix(path, fc.pathInfo))

	// TODO: is it possible to delay this and avoid saving everything in the context?
	// SCRIPT_FILENAME is the absolute path of SCRIPT_NAME
	fc.scriptFilename = sanitizedPathJoin(fc.documentRoot, fc.scriptName)

	// see if a php_server worker or global worker matches the request path
	// aka: root + request path == worker.filename
	if fc.worker = fc.server.workersByPath[fc.scriptFilename]; fc.worker == nil {
		fc.worker = globalWorkersByPath[fc.scriptFilename]
	}

	return nil
}

// invalidWindowsScriptPath reports whether p can name another file than the one matched, through reserved characters (wildcards, alternate data streams) or an 8.3 alias.
func invalidWindowsScriptPath(p string) bool {
	// bytes suffice: reserved characters are ASCII, and UTF-8 continuation bytes are >= 0x80
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c < 0x20, c == '<', c == '>', c == ':', c == '"', c == '|', c == '?', c == '*':
			return true
		}
	}

	return hasWindowsShortName(p)
}

const windowsShortNamePunctuation = "$%'-_@~`!(){}^#&"

// possibleWindowsShortNamePart mirrors Caddy's file server: non-ASCII is accepted since Windows may allow it in 8.3 names.
func possibleWindowsShortNamePart(s string) bool {
	for _, c := range s {
		if c >= utf8.RuneSelf ||
			(c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			strings.ContainsRune(windowsShortNamePunctuation, c) {
			continue
		}

		return false
	}

	return true
}

// hasWindowsShortName reports whether a component of p has the syntax of an NTFS 8.3 short name, like Caddy's file server.
func hasWindowsShortName(p string) bool {
	for _, component := range strings.FieldsFunc(p, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		component = strings.TrimRight(component, ". ")
		base, extension, hasExtension := strings.Cut(component, ".")
		if utf8.RuneCountInString(base) > 8 || !possibleWindowsShortNamePart(base) ||
			(hasExtension && (utf8.RuneCountInString(extension) > 3 || !possibleWindowsShortNamePart(extension))) {
			continue
		}

		tilde := strings.LastIndexByte(base, '~')
		if tilde <= 0 || tilde == len(base)-1 {
			continue
		}

		digits := true
		for _, c := range base[tilde+1:] {
			if c < '0' || c > '9' {
				digits = false

				break
			}
		}

		if digits {
			return true
		}
	}

	return false
}

// cleanRequestPath resolves dot segments as Caddy's matchers do, so the script run is the one they matched.
func cleanRequestPath(reqPath string, windows bool) string {
	if windows {
		reqPath = strings.ReplaceAll(reqPath, `\`, "/")
	}

	if !strings.Contains(reqPath, "/.") {
		return reqPath
	}

	if windows {
		// mirror Caddy's normalizeWindowsPath, which trims "..." to an empty segment before cleaning
		segments := strings.Split(reqPath, "/")
		for i, segment := range segments {
			if segment != "." && segment != ".." {
				segments[i] = strings.TrimRight(segment, ". ")
			}
		}
		reqPath = strings.Join(segments, "/")
	}

	cleaned := path.Clean("/" + reqPath)
	if cleaned != "/" && strings.HasSuffix(reqPath, "/") {
		cleaned += "/"
	}

	return cleaned
}

// escapedPathSelectsAnotherScript reports whether cleaning the escaped path, as Caddy's path matchers do for patterns containing "%", leads to another script than cleaning the decoded one.
func escapedPathSelectsAnotherScript(u *url.URL, splitPath []string, windows bool) bool {
	if windows && windowsTrimmedSegment(u) {
		return true
	}

	// on Windows, those matchers read a backslash, escaped even without RawPath, as an escaped separator
	backslash := windows && strings.Contains(u.Path, `\`)
	if u.RawPath == "" && !backslash {
		return false
	}

	escaped, err := url.PathUnescape(mergeSlashes(cleanRequestPath(u.EscapedPath(), windows)))
	if err != nil {
		return true
	}

	if backslash {
		escaped = strings.ReplaceAll(escaped, `\`, "/")
	}

	if splitPath == nil {
		splitPath = []string{".php"}
	}

	return scriptPart(mergeSlashes(cleanRequestPath(u.Path, windows)), splitPath) != scriptPart(escaped, splitPath)
}

// mergeSlashes mirrors path matchers and sanitizedPathJoin, unlike cleanRequestPath which keeps PATH_INFO intact.
func mergeSlashes(p string) string {
	idx := strings.Index(p, "//")
	if idx == -1 {
		return p
	}

	var b strings.Builder
	b.Grow(len(p))
	b.WriteString(p[:idx+1])

	prevSlash := true
	for i := idx + 2; i < len(p); i++ {
		c := p[i]
		if c == '/' {
			if prevSlash {
				continue
			}
			prevSlash = true
		} else {
			prevSlash = false
		}
		b.WriteByte(c)
	}

	return b.String()
}

// windowsTrimmedSegment reports whether a path segment ends with an encoded dot or space, or holds only dots and spaces:
// Windows ignores trailing dots and spaces, and Caddy's "%" matchers and FrankenPHP do not trim them the same way.
func windowsTrimmedSegment(u *url.URL) bool {
	p := u.RawPath
	if p == "" {
		if !strings.Contains(u.Path, " ") && !strings.Contains(u.Path, "...") {
			return false
		}

		p = u.EscapedPath()
	} else if !strings.Contains(p, "%2e") && !strings.Contains(p, "%2E") && !strings.Contains(p, "%20") && !strings.Contains(p, "...") {
		return false
	}

	start := 0
	for i := 0; i <= len(p); i++ {
		sep := 0
		switch {
		case i == len(p), p[i] == '/', p[i] == '\\':
			sep = 1
		case p[i] == '%' && i+2 < len(p) && (strings.EqualFold(p[i+1:i+3], "2f") || strings.EqualFold(p[i+1:i+3], "5c")):
			sep = 3
		}

		if sep == 0 {
			continue
		}

		if segment := p[start:i]; segment != "." && segment != ".." {
			trimmed := strings.TrimRight(segment, ". ")
			if (trimmed == "" && segment != "") || (len(trimmed) >= 3 && (strings.EqualFold(trimmed[len(trimmed)-3:], "%2e") || trimmed[len(trimmed)-3:] == "%20")) {
				return true
			}
		}

		i += sep - 1
		start = i + 1
	}

	return false
}

func scriptPart(path string, splitPath []string) string {
	if pos := splitPos(path, splitPath); pos > -1 {
		return path[:pos]
	}

	return path
}

// splitPos returns the index where path should be split based on splitPath.
// example: if splitPath is [".php"]
// "/path/to/script.php/some/path": ("/path/to/script.php", "/some/path")
//
// Matching is strictly ASCII case-insensitive. Bytes >= utf8.RuneSelf in path
// never match any split entry: split strings are validated ASCII-only and
// lower-cased in WithRequestSplitPath, so any Unicode equivalence (e.g.
// fullwidth or mathematical letters folding to ASCII) would let an attacker
// upload a file whose name contains such code points and have it served as
// PHP. See GHSA-3g8v-8r37-cgjm and GHSA-v4h7-cj44-8fc8.
func splitPos(path string, splitPath []string) int {
	if len(splitPath) == 0 {
		return 0
	}

	pathLen := len(path)

	for _, split := range splitPath {
		splitLen := len(split)
		if splitLen == 0 || splitLen > pathLen {
			continue
		}

		for i := 0; i <= pathLen-splitLen; i++ {
			match := true
			for j := range splitLen {
				c := path[i+j]
				if c >= utf8.RuneSelf {
					match = false

					break
				}

				if 'A' <= c && c <= 'Z' {
					c += 'a' - 'A'
				}

				if c != split[j] {
					match = false

					break
				}
			}

			if match {
				pos := i + splitLen
				// the split must end the path or a whole path segment, like
				// the "*.php/*" route matcher: a split inside a filename
				// ("/a.php.txt/b.php") would run a script the router never matched
				if pos != pathLen && path[pos] != '/' {
					continue
				}

				return pos
			}
		}
	}

	return -1
}

func updateRequestInfo(thread *phpThread, info *C.sapi_request_info) (*C.char, C.bool) {
	fc := thread.handler.frankenPHPContext()
	request := fc.request

	// PHP stats this as the executed script (getlastmod(), session cache limiters...), unlike the PATH_TRANSLATED CGI variable
	info.path_translated = thread.copyCString(fc.scriptFilename)

	if request == nil {
		info.cookie_data = nil
		return nil, true
	}

	// Only mark bodyless requests as already read when no bytes are declared,
	// so middleware passing http.NoBody (or nil) with a positive ContentLength
	// still hits go_read_post()'s incomplete-body rejection.
	noBody := C.bool((request.Body == nil || request.Body == http.NoBody) && request.ContentLength <= 0)

	preparedEnvLen := len(fc.env) + len(fc.server.env)
	if preparedEnvLen != 0 {
		registerPreparedEnv(fc, preparedEnvLen)
	}

	if m, ok := cStringHTTPMethods[request.Method]; ok {
		info.request_method = m
	} else {
		info.request_method = thread.copyCString(request.Method)
	}
	info.query_string = thread.copyCString(request.URL.RawQuery)
	info.content_length = C.zend_long(request.ContentLength)

	if contentType := request.Header["Content-Type"]; len(contentType) > 0 && contentType[0] != "" {
		info.content_type = thread.copyCString(contentType[0])
	}

	// Prefill cookie_data so frankenphp_read_cookies() avoids a separate CGO round-trip.
	info.cookie_data = copyCookiesCString(thread, request)

	// without the query string, which Phar::webPhar() would read as part of the entry; validate() rejects "?" in the path
	info.request_uri = thread.copyCStringConcat(fc.scriptName, fc.pathInfo)

	info.proto_num = C.int(request.ProtoMajor*1000 + request.ProtoMinor)

	if authorizationHeader := request.Header["Authorization"]; len(authorizationHeader) > 0 && authorizationHeader[0] != "" {
		return thread.copyCString(authorizationHeader[0]), noBody
	}

	return nil, noBody
}

// go_update_request_info updates the sapi_request_info struct
// See: https://github.com/php/php-src/blob/345e04b619c3bc11ea17ee02cdecad6ae8ce5891/main/SAPI.h#L72
//
//export go_update_request_info
func go_update_request_info(threadIndex C.uintptr_t, info *C.sapi_request_info) (*C.char, C.bool) {
	return updateRequestInfo(phpThreads[threadIndex], info)
}

// SanitizedPathJoin performs filepath.Join(root, reqPath) that
// is safe against directory traversal attacks. It uses logic
// similar to that in the Go standard library, specifically
// in the implementation of http.Dir. The root is assumed to
// be a trusted path, but reqPath is not; and the output will
// never be outside of root. The resulting path can be used
// with the local file system.
//
// Adapted from https://github.com/caddyserver/caddy/blob/master/modules/caddyhttp/reverseproxy/fastcgi/fastcgi.go
// Copyright 2015 Matthew Holt and The Caddy Authors
func sanitizedPathJoin(root, reqPath string) string {
	if root == "" {
		root = "."
	}

	// Clean with "path", not "filepath": on Windows filepath.Clean keeps the
	// ".." behind a leading "//" (UNC prefix), letting reqPath escape root.
	relPath := path.Clean(ensureLeadingSlash(reqPath))[1:]
	// A cleaned rooted path is always local on POSIX: only Windows needs the check
	if runtime.GOOS == "windows" && relPath != "" && !filepath.IsLocal(relPath) {
		// path is unsafe (see https://github.com/golang/go/issues/56336#issuecomment-1416214885)
		return root
	}

	joined := filepath.Join(root, filepath.FromSlash(relPath))

	// filepath.Join also cleans the path, and cleaning strips
	// the trailing slash, so we need to re-add it afterward.
	// if the length is 1, then it's a path to the root,
	// and that should return ".", so we don't append the separator.
	if strings.HasSuffix(reqPath, "/") && len(reqPath) > 1 {
		joined += separator
	}

	return joined
}

// splitRemoteAddr splits "host:port" leniently: a missing port is accepted.
// A malformed value such as "[" must not panic, as that would unwind out of
// the go_register_server_variables cgo callback and crash the whole process.
func splitRemoteAddr(remoteAddr string) (ip, port string) {
	// CutLast yields (remoteAddr, "") when there is no colon, i.e. no port.
	ip, port, _ = strings.CutLast(remoteAddr, ":")

	if len(ip) >= 2 && ip[0] == '[' && ip[len(ip)-1] == ']' {
		ip = ip[1 : len(ip)-1]
	}

	return ip, port
}

const separator = string(filepath.Separator)

func ensureLeadingSlash(path string) string {
	if path == "" || path[0] == '/' {
		return path
	}

	return "/" + path
}

// toUnsafeChar returns a *C.char pointing at the backing bytes the Go string.
// If C does not store the string, it may be passed directly in a Cgo call (most efficient).
// If C stores the string, it must be pinned explicitly instead (inefficient).
// C may never modify the string.
func toUnsafeChar(s string) *C.char {
	return (*C.char)(unsafe.Pointer(unsafe.StringData(s)))
}

// initialize a global zend_string that must never be freed and is ignored by GC
func newPersistentZendString(str string) *C.zend_string {
	return C.frankenphp_init_persistent_string(toUnsafeChar(str), C.size_t(len(str)))
}

// Protocol versions, in Apache mod_ssl format: https://httpd.apache.org/docs/current/mod/mod_ssl.html
// Note that these are slightly different from SupportedProtocols in caddytls/config.go
func tlsProtocol(proto uint16) *C.zend_string {
	switch proto {
	case tls.VersionTLS10:
		return C.frankenphp_strings.tls1
	case tls.VersionTLS11:
		return C.frankenphp_strings.tls11
	case tls.VersionTLS12:
		return C.frankenphp_strings.tls12
	case tls.VersionTLS13:
		return C.frankenphp_strings.tls13
	default:
		return C.frankenphp_strings.empty
	}
}
