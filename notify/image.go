package notify

import (
	"encoding/base64"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-kit/output"
)

// Limits of the images of one email, in bytes: MaxImage for each image and MaxImages for all together. An
// image is refused above them, before anything is sent.
const (
	MaxImage  = 1 << 20
	MaxImages = 4 << 20
)

// maxImageID keeps the Content-ID header well below the line limit of SMTP.
const maxImageID = 128

// Image is a picture an email carries in itself. The application hands over its content; the kit reads no
// file and fetches no address.
type Image struct {
	// ID is the name the HTML refers to: <img src="cid:logo"> shows the image with the ID "logo". It
	// consists of ASCII letters, digits, "-" and "_", with single dots between them, optionally followed by
	// "@" and a domain of the same characters, 128 characters at most. No two images of a message share an
	// ID, not even in another case.
	ID string
	// Data is the content of a PNG or JPEG file. Its type is recognised from the content.
	Data []byte
}

var imageID = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*(@[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*)?$`)

// checkImages refuses images an email must not carry. An error names an image by its position, never by its
// ID, which is not checked yet.
func checkImages(images []Image, html string, redactText func(string) string) error {
	if len(images) == 0 {
		return nil
	}
	refuse := func(format string, a ...any) error {
		return &Error{Code: output.CodeInvalidRequest, Message: fmt.Sprintf(format, a...)}
	}
	if html == "" {
		return refuse("the message has images but no HTML version that shows them")
	}
	seen := make(map[string]bool, len(images))
	total := 0
	for i, image := range images {
		// The HTML is redacted, so an ID that holds a secret would no longer match its reference.
		if len(image.ID) > maxImageID || !imageID.MatchString(image.ID) || redactText(image.ID) != image.ID {
			return refuse("the ID of image %d is not valid", i+1)
		}
		id := strings.ToLower(image.ID)
		if seen[id] {
			return refuse("the ID of image %d is already in use", i+1)
		}
		seen[id] = true
		if len(image.Data) > MaxImage {
			return refuse("image %d is too large", i+1)
		}
		if total += len(image.Data); total > MaxImages {
			return refuse("the images of the message are too large together")
		}
		if t := imageType(image.Data); t != "image/png" && t != "image/jpeg" {
			return refuse("image %d is neither a PNG nor a JPEG", i+1)
		}
	}
	return nil
}

func imageType(data []byte) string { return http.DetectContentType(data) }

// writeImage adds image, which has passed checkImages, as an inline part.
func writeImage(parts *multipart.Writer, image Image) {
	w, _ := parts.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {imageType(image.Data)},
		"Content-Transfer-Encoding": {"base64"},
		"Content-ID":                {"<" + image.ID + ">"},
		"Content-Disposition":       {"inline"},
	})
	const line = 76
	text := base64.StdEncoding.EncodeToString(image.Data)
	for len(text) > line {
		_, _ = io.WriteString(w, text[:line]+"\r\n")
		text = text[line:]
	}
	_, _ = io.WriteString(w, text)
}
