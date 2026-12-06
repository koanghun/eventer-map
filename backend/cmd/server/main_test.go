package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"

	"eventer-map-backend/internal/mailer"
	"eventer-map-backend/internal/middleware"
)

// invoke sends a raw API Gateway HTTP API (payload format 2.0) event through the
// same JSON boundary the Lambda runtime uses.
func invoke(t *testing.T, h http.Handler, event events.APIGatewayV2HTTPRequest) events.APIGatewayV2HTTPResponse {
	t.Helper()
	event.Version = "2.0"
	event.RouteKey = "$default"
	event.RequestContext.DomainName = "abc123.execute-api.ap-northeast-1.amazonaws.com"
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	out, err := lambda.NewHandler(lambdaHandler(h)).Invoke(context.Background(), payload)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	var resp events.APIGatewayV2HTTPResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return resp
}

func v2Event(method, rawPath string) events.APIGatewayV2HTTPRequest {
	return events.APIGatewayV2HTTPRequest{
		RawPath: rawPath,
		RequestContext: events.APIGatewayV2HTTPRequestContext{
			HTTP: events.APIGatewayV2HTTPRequestContextHTTPDescription{Method: method, Path: rawPath},
		},
	}
}

func TestLambdaHandlerRoutesMethodPathAndQuery(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events/{eventId}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.PathValue("eventId")+"|"+r.URL.Query().Get("q")+"|"+r.Header.Get("Authorization"))
	})

	event := v2Event(http.MethodGet, "/events/42")
	event.RawQueryString = "q=%E6%9D%B1%E4%BA%AC%2C%E5%A4%A7%E9%98%AA"
	event.Headers = map[string]string{"authorization": "Bearer token-value"}

	resp := invoke(t, mux, event)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %q", resp.StatusCode, resp.Body)
	}
	if want := "42|東京,大阪|Bearer token-value"; resp.Body != want {
		t.Fatalf("body = %q, want %q", resp.Body, want)
	}
}

func TestLambdaHandlerRoundTripsCookies(t *testing.T) {
	var gotRefresh string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("refreshToken"); err == nil {
			gotRefresh = c.Value
		}
		http.SetCookie(w, &http.Cookie{Name: "refreshToken", Value: "new", Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode})
		http.SetCookie(w, &http.Cookie{Name: "other", Value: "1"})
		w.WriteHeader(http.StatusOK)
	})

	event := v2Event(http.MethodPost, "/auth/refresh")
	event.Cookies = []string{"theme=dark", "refreshToken=old"}

	resp := invoke(t, h, event)

	if gotRefresh != "old" {
		t.Errorf("request refreshToken = %q, want %q", gotRefresh, "old")
	}
	want := []string{"refreshToken=new; Path=/; HttpOnly; Secure; SameSite=None", "other=1"}
	if !slices.Equal(resp.Cookies, want) {
		t.Errorf("response cookies = %q, want %q", resp.Cookies, want)
	}
}

func TestLambdaHandlerDecodesBinaryMultipartUpload(t *testing.T) {
	image := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0xff, 0xfe}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("profileImage", "a.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = part.Write(image)
	_ = form.Close()

	var got []byte
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("profileImage")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		got, _ = io.ReadAll(file)
		w.WriteHeader(http.StatusCreated)
	})

	event := v2Event(http.MethodPost, "/artists")
	event.Headers = map[string]string{"content-type": form.FormDataContentType()}
	event.Body = base64.StdEncoding.EncodeToString(body.Bytes())
	event.IsBase64Encoded = true

	resp := invoke(t, h, event)

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if !bytes.Equal(got, image) {
		t.Fatalf("uploaded bytes = %x, want %x", got, image)
	}
}

// HTTP API delivers repeated/list headers as one comma-joined string and the
// adapter splits it, so Header.Get must still see the whole list.
func TestLambdaHandlerKeepsAcceptLanguageList(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, mailer.NormalizeLang(r.Header.Get("Accept-Language")))
	})

	event := v2Event(http.MethodPost, "/auth/signup")
	event.Headers = map[string]string{"accept-language": "fr-FR,ko;q=0.9,en;q=0.8"}

	resp := invoke(t, h, event)

	if resp.Body != "ko" {
		t.Fatalf("language = %q, want %q", resp.Body, "ko")
	}
}

func TestLambdaHandlerPassesPreflightToCORSMiddleware(t *testing.T) {
	const origin = "https://d123.cloudfront.net"
	t.Setenv("CORS_ORIGINS", origin)

	event := v2Event(http.MethodOptions, "/events")
	event.Headers = map[string]string{"origin": origin}

	resp := invoke(t, middleware.CORS(http.NotFoundHandler()), event)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if got := resp.Headers["Access-Control-Allow-Origin"]; got != origin {
		t.Errorf("allow origin = %q, want %q", got, origin)
	}
	if got := resp.Headers["Access-Control-Allow-Credentials"]; got != "true" {
		t.Errorf("allow credentials = %q, want true", got)
	}
}

func TestOriginVerifyEnabled(t *testing.T) {
	cases := []struct {
		name, env, lambda, secret string
		want                      bool
	}{
		{"local env skips verification", "local", "", "s3cret", false},
		{"empty env off Lambda skips verification", "", "", "s3cret", false},
		{"Lambda enforces verification", "prod", "eventer-map-api", "s3cret", true},
		{"Lambda without stage still enforces", "", "eventer-map-api", "s3cret", true},
		{"non-local stage enforces off Lambda", "prod", "", "s3cret", true},
		{"no secret disables verification", "prod", "eventer-map-api", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ENV", tc.env)
			t.Setenv("AWS_LAMBDA_FUNCTION_NAME", tc.lambda)
			if got := originVerifyEnabled(tc.secret); got != tc.want {
				t.Fatalf("originVerifyEnabled(%q) = %v, want %v", tc.secret, got, tc.want)
			}
		})
	}
}
