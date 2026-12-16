package common

import (
	"crypto/tls"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

const NetworkErrorMessage = "Network connection failed or server not responding"

// Recognize socket, DNS, Redis redirect, TLS, and net/http transport diagnostics
// so internal hostnames, private IPs, ports, and URL credentials are not exposed.
var networkDiagnosticPattern = regexp.MustCompile(`(?i)\b(?:dial|read|write|accept|connect|proxyconnect) (?:tcp[46]?|udp[46]?|unix(?:gram|packet)?)\b` +
	`|\bdial failed to (?:wss?|https?)://|\b(?:connect|getaddrinfo|getnameinfo) (?:ECONNREFUSED|ECONNRESET|ETIMEDOUT|ENOTFOUND|EAI_AGAIN|EHOSTUNREACH|ENETUNREACH)\b` +
	`|\b(?:failed to|unable to|could not|cannot) connect to (?:server at |host )?["']?(?:[a-z0-9.-]+:[0-9]+|(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b|(?:rediss?|https?|wss?)://)` +
	`|\blookup \S+(?: on \S+|: (?:no such host|server misbehaving|i/o timeout))` +
	`|\b[a-z][a-z0-9.-]*:[0-9]+(?:\s*:\s*|\s+)(?:connect(?:ion)?|i/o timeout|no route|unreachable|timed out)\b` +
	`|\b(?:get|head|post|put|patch|delete|options|connect|parse) "(?:https?|wss?|rediss?|socks5h?)://[^"]*":` +
	`|\b(?:moved|ask) [0-9]+ \S+:[0-9]+|\bx509:` +
	`|\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}:[0-9]+\b|\[[a-f0-9:.]*:[a-f0-9:.]*(?:%[^\]\s]+)?\]:[0-9]+\b`)

// IsNetworkError reports whether err carries transport/network diagnostic details.
func IsNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var urlErr *url.Error
	var opErr *net.OpError
	var dnsErr *net.DNSError
	var addrErr *net.AddrError
	var tlsErr *tls.CertificateVerificationError
	return errors.As(err, &urlErr) || errors.As(err, &opErr) || errors.As(err, &dnsErr) ||
		errors.As(err, &addrErr) || errors.As(err, &tlsErr) || networkDiagnosticPattern.MatchString(err.Error())
}

// PublicError redacts transport/network details before exposing err to clients or stored logs.
func PublicError(err error) error {
	if err == nil {
		return nil
	}
	if IsNetworkError(err) {
		return errors.New(NetworkErrorMessage)
	}
	return err
}

// PublicErrorText redacts already-formatted error text that contains transport/network details.
func PublicErrorText(message string) string {
	if networkDiagnosticPattern.MatchString(message) {
		return NetworkErrorMessage
	}
	return message
}

// PublicErrorFieldsJSON redacts diagnostic fields in stored JSON records while
// preserving all other fields byte-for-byte.
func PublicErrorFieldsJSON(raw string) string {
	if raw == "" {
		return raw
	}
	if !gjson.Valid(raw) {
		if PublicErrorText(raw) != raw {
			return "{}"
		}
		return raw
	}

	var out strings.Builder
	last := 0
	var visit func(gjson.Result, bool)
	visit = func(value gjson.Result, diagnostic bool) {
		switch value.Type {
		case gjson.JSON:
			value.ForEach(func(key, child gjson.Result) bool {
				switch strings.ToLower(key.Str) {
				case "error", "errors", "end_error", "database_error", "error_message", "errormessage",
					"last_error", "lasterror", "error_description", "reason", "fail_reason", "failreason",
					"status_reason", "reject_reason", "message", "detail", "description", "content_parts":
					visit(child, true)
				case "address", "host", "hostname", "ip", "port", "url", "endpoint":
					message := value.Get("message").Str
					if diagnostic || PublicErrorText(message) != message {
						out.WriteString(raw[last:child.Index])
						out.WriteString("null")
						last = child.Index + len(child.Raw)
					}
				case "result":
					if child.Type == gjson.String && !strings.HasPrefix(child.Str, "http://") && !strings.HasPrefix(child.Str, "https://") && !strings.HasPrefix(child.Str, "data:") {
						visit(child, true)
					} else {
						visit(child, diagnostic)
					}
				default:
					visit(child, diagnostic)
				}
				return true
			})
		case gjson.String:
			if diagnostic {
				if public := PublicErrorText(value.Str); public != value.Str {
					out.WriteString(raw[last:value.Index])
					out.WriteString(strconv.Quote(public))
					last = value.Index + len(value.Raw)
				}
			}
		}
	}
	root := gjson.Parse(raw)
	visit(root, root.Type == gjson.String)
	if last == 0 {
		return raw
	}
	out.WriteString(raw[last:])
	return out.String()
}
