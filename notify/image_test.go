package notify

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// padded extends a valid image to size bytes; trailing bytes do not change its type.
func padded(data []byte, size int) []byte {
	return append(bytes.Clone(data), make([]byte, size-len(data))...)
}

// readParts returns the parts of a multipart body of the wanted type.
func readParts(t *testing.T, contentType, want string, body io.Reader) (headers []map[string][]string, bodies [][]byte) {
	t.Helper()
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != want {
		t.Fatalf("content type %q, want %s: %v", contentType, want, err)
	}
	if want == "multipart/related" && params["type"] != "text/html" {
		t.Errorf("root type of %q", contentType)
	}
	reader := multipart.NewReader(body, params["boundary"])
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			return headers, bodies
		}
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		headers, bodies = append(headers, part.Header), append(bodies, raw)
	}
}

func TestSMTPEmbedsTheImagesOfTheHTML(t *testing.T) {
	srv := startSMTP(t, false, true, "PLAIN")
	images := map[string]Image{
		"image/png":  {ID: "logo", Data: padded(testPNG(t), 2000)},
		"image/jpeg": {ID: "photo.1@example.com", Data: testJPEG(t)},
	}
	html := `<img src="cid:logo"><p>ä</p><img src="cid:photo.1@example.com">`
	msg := Message{Subject: "Report", Text: "plain", HTML: html, Images: []Image{images["image/png"], images["image/jpeg"]}}
	if err := srv.sender(t, nil).Send(context.Background(), srv.channel(StartTLS), msg); err != nil {
		t.Fatal(err)
	}
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, l := range strings.Split(srv.data, "\n") {
		if len(l) > 76 && !strings.HasPrefix(l, "Content-") {
			t.Errorf("line of %d characters: %q", len(l), l)
		}
	}
	m, err := mail.ReadMessage(strings.NewReader(srv.data))
	if err != nil {
		t.Fatal(err)
	}
	headers, bodies := readParts(t, m.Header.Get("Content-Type"), "multipart/alternative", m.Body)
	if len(headers) != 2 || headers[0]["Content-Type"][0] != `text/plain; charset="utf-8"` || string(bodies[0]) != "plain" {
		t.Fatalf("parts %v", headers)
	}
	headers, bodies = readParts(t, headers[1]["Content-Type"][0], "multipart/related", bytes.NewReader(bodies[1]))
	if len(headers) != 3 || headers[0]["Content-Type"][0] != `text/html; charset="utf-8"` {
		t.Fatalf("related parts %v", headers)
	}
	gotHTML, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(bodies[0])))
	if err != nil || string(gotHTML) != html {
		t.Errorf("html = %q: %v", gotHTML, err)
	}
	byID := map[string]Image{}
	for i, h := range headers[1:] {
		data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(bodies[i+1])))
		if err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSuffix(strings.TrimPrefix(h["Content-Id"][0], "<"), ">")
		byID[id] = Image{ID: id, Data: data}
		if want := images[h["Content-Type"][0]]; want.ID != id || h["Content-Disposition"][0] != "inline" {
			t.Errorf("headers %v", h)
		}
	}
	references := regexp.MustCompile(`cid:([^"]+)`).FindAllStringSubmatch(string(gotHTML), -1)
	if len(references) != len(msg.Images) {
		t.Fatalf("references %q", references)
	}
	for i, reference := range references {
		if !reflect.DeepEqual(byID[reference[1]], msg.Images[i]) {
			t.Errorf("%s does not lead to its unchanged image", reference[0])
		}
	}
}

func TestSMTPRefusesInvalidImagesBeforeSending(t *testing.T) {
	logo := testPNG(t)
	one := func(id string, data []byte) []Image { return []Image{{ID: id, Data: data}} }
	full := padded(logo, MaxImage)
	secret := invented("mail-pass")
	cases := map[string]Message{
		"no HTML":           {Images: one("logo", logo)},
		"blank HTML":        {HTML: " \r\n", Images: one("logo", logo)},
		"GIF":               {HTML: "x", Images: one("logo", []byte("GIF89a demo"))},
		"SVG":               {HTML: "x", Images: one("logo", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))},
		"no content":        {HTML: "x", Images: one("logo", nil)},
		"too large":         {HTML: "x", Images: one("logo", padded(logo, MaxImage+1))},
		"too large in sum":  {HTML: "x", Images: []Image{{"a", full}, {"b", full}, {"c", full}, {"d", full}, {"e", logo}}},
		"no ID":             {HTML: "x", Images: one("", logo)},
		"header in ID":      {HTML: "x", Images: one("logo>\r\nBcc: other@example.com", logo)},
		"line end after ID": {HTML: "x", Images: one("logo\n", logo)},
		"space in ID":       {HTML: "x", Images: one("my logo", logo)},
		"bracket in ID":     {HTML: "x", Images: one("logo>", logo)},
		"percent in ID":     {HTML: "x", Images: one("logo%20", logo)},
		"letter not ASCII":  {HTML: "x", Images: one("lögo", logo)},
		"two dots in ID":    {HTML: "x", Images: one("logo..png", logo)},
		"two domains in ID": {HTML: "x", Images: one("a@b@c", logo)},
		"long ID":           {HTML: "x", Images: one(strings.Repeat("a", maxImageID+1), logo)},
		"secret in ID":      {HTML: "x", Images: one(secret, logo)},
		"same ID twice":     {HTML: "x", Images: []Image{{"logo", logo}, {"logo", logo}}},
		"same ID but case":  {HTML: "x", Images: []Image{{"logo", logo}, {"Logo", logo}}},
		"second is invalid": {HTML: "x", Images: []Image{{"logo", logo}, {"other", []byte("text")}}},
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			srv := startSMTP(t, false, true, "PLAIN")
			attempts := 0
			msg.Text = "plain"
			err := srv.sender(t, &attempts).Send(context.Background(), srv.channel(StartTLS), msg)
			if code := codeOfErr(t, err); code != output.CodeInvalidRequest || attempts != 0 {
				t.Errorf("code = %s, attempts = %d (%v)", code, attempts, err)
			}
			if strings.ContainsAny(err.Error(), "\r\n") || strings.Contains(err.Error(), secret) {
				t.Errorf("the error repeats the ID: %q", err)
			}
			srv.mu.Lock()
			defer srv.mu.Unlock()
			if srv.authSeen || srv.from != "" {
				t.Error("the server was contacted")
			}
		})
	}
}

func TestImagesUpToTheLimitsAreAccepted(t *testing.T) {
	full := padded(testPNG(t), MaxImage)
	images := []Image{{strings.Repeat("a", maxImageID), full}, {"b", full}, {"c", full}, {"d", full}}
	if err := checkImages(images, "x", func(s string) string { return s }); err != nil {
		t.Error(err)
	}
}

func TestOtherChannelsIgnoreInvalidImages(t *testing.T) {
	channels := map[string]func(url string) Channel{
		"webhook":  func(url string) Channel { return Webhook{URL: url, Key: invented("hook-key"), Headers: testHeaders} },
		"slack":    func(url string) Channel { return Slack{URL: url} },
		"telegram": func(url string) Channel { return Telegram{Token: invented("bot"), ChatID: "-100123", BaseURL: url} },
	}
	for name, channel := range channels {
		t.Run(name, func(t *testing.T) {
			srv, rec := serve(t, status(http.StatusOK))
			with := testMessage
			with.Images = []Image{{ID: "not valid\r\n", Data: []byte("no image")}}
			for _, msg := range []Message{testMessage, with} {
				if err := newSender(t, Options{}).Send(context.Background(), channel(srv.URL), msg); err != nil {
					t.Fatal(err)
				}
			}
			if got := rec.all(); len(got) != 2 || !reflect.DeepEqual(got[0], got[1]) {
				t.Errorf("requests differ: %v", got)
			}
		})
	}
}

// The expected text is the whole email, so nothing about a message without images changes unnoticed.
func TestEmailWithoutImagesKeepsItsExactForm(t *testing.T) {
	const head = "From: \"Demo\" <sender@example.com>\r\nTo: <ops@example.com>\r\nSubject: Report\r\n" +
		"Date: Fri, 02 Jan 2026 03:04:05 +0000\r\nMIME-Version: 1.0\r\n"
	cases := map[string]struct {
		message prepared
		want    string
	}{
		"text": {prepared{subject: "Report", text: "one\ntwo ä"}, head +
			"Content-Type: text/plain; charset=\"utf-8\"\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
			"one\r\ntwo =C3=A4"},
		"HTML": {prepared{subject: "Report", text: "one", html: "<p>ä</p>"}, head +
			"Content-Type: multipart/alternative; boundary=BOUNDARY\r\n\r\n" +
			"--BOUNDARY\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n" +
			"one\r\n" +
			"--BOUNDARY\r\nContent-Transfer-Encoding: quoted-printable\r\nContent-Type: text/html; charset=\"utf-8\"\r\n\r\n" +
			"<p>=C3=A4</p>\r\n--BOUNDARY--\r\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := string(emailOf(&mail.Address{Name: "Demo", Address: "sender@example.com"},
				[]*mail.Address{{Address: "ops@example.com"}}, c.message, fixedNow))
			if found := regexp.MustCompile(`boundary=(\w+)`).FindStringSubmatch(got); found != nil {
				got = strings.ReplaceAll(got, found[1], "BOUNDARY")
			}
			if got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}
