package connect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/tollbit/cli/internal/client"
)

// InvokeRequest is the assembled HTTP call to the provider.
type InvokeRequest struct {
	Method  string
	URL     string
	Headers http.Header
	Body    io.Reader
}

// BuildInvokeRequest builds the provider HTTP request.
func BuildInvokeRequest(baseURL string, cmd *Command, flags ParsedFlags, authToken, property string) (InvokeRequest, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	path, err := substitutePath(cmd.PathTemplate, flags.Path)
	if err != nil {
		return InvokeRequest{}, err
	}
	u, err := url.Parse(base + path)
	if err != nil {
		return InvokeRequest{}, err
	}
	q := u.Query()
	for k, v := range flags.Query {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()

	hdr := make(http.Header)
	// x-tollbit-agent-usage-token and x-tollbit-agent-payment-token are deprecated
	// names for x-tollbit-auth-token. Send all three until every function reads
	// the new header; DEV-506 drops the two old ones.
	hdr.Set("x-tollbit-auth-token", authToken)
	hdr.Set("x-tollbit-agent-usage-token", authToken)
	hdr.Set("x-tollbit-agent-payment-token", authToken)
	hdr.Set("x-tollbit-property", property)

	var body io.Reader
	if flags.BodyFile != "" {
		var data []byte
		if flags.BodyFile == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(flags.BodyFile)
		}
		if err != nil {
			return InvokeRequest{}, err
		}
		body = bytes.NewReader(data)
		hdr.Set("Content-Type", "application/json")
	} else if len(flags.Body) > 0 {
		b, err := json.Marshal(flags.Body)
		if err != nil {
			return InvokeRequest{}, err
		}
		body = bytes.NewReader(b)
		hdr.Set("Content-Type", "application/json")
	}

	return InvokeRequest{
		Method:  cmd.Method,
		URL:     u.String(),
		Headers: hdr,
		Body:    body,
	}, nil
}

func substitutePath(template string, pathVals map[string]string) (string, error) {
	out := template
	for name, val := range pathVals {
		placeholder := "{" + name + "}"
		if !strings.Contains(out, placeholder) {
			continue
		}
		out = strings.ReplaceAll(out, placeholder, url.PathEscape(val))
	}
	if strings.Contains(out, "{") {
		return "", fmt.Errorf("missing path parameter(s) for %s", template)
	}
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out, nil
}

// DoInvoke executes the provider request and writes the response body to stdout.
func DoInvoke(ctx context.Context, req InvokeRequest, stdout io.Writer) (int, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.URL, req.Body)
	if err != nil {
		return 1, err
	}
	httpReq.Header = req.Headers.Clone()
	if httpReq.Header.Get("Accept") == "" {
		httpReq.Header.Set("Accept", "*/*")
	}

	resp, err := client.New(120*time.Second, nil).Do(httpReq)
	if err != nil {
		return 1, err
	}
	defer resp.Body.Close()

	_, _ = io.Copy(stdout, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 1, fmt.Errorf("provider returned %s", resp.Status)
	}
	return 0, nil
}
