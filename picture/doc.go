// Package picture recognises and decodes PNG, JPEG, GIF and WebP images from untrusted content.
//
// Peek reads format and size from the start of a file. Decode reads the whole image from any io.Reader and returns an
// image.Image, which tui.ImageView shows. Both tell the format by the content, never by a file name.
//
// A JPEG is turned as its EXIF orientation says, and its size is that of the turned image. Of a GIF, Decode returns
// the first frame.
//
// # Always enforced
//
// Only the header is read before the number of pixels is checked, so an image over the limit is never decoded. No more
// than one byte over the limit of bytes is read.
//
// Damaged content is ErrDamaged, also where a decoder panics on it. Broken EXIF data counts as none. Decode ends with
// the error of its context when that ends.
//
// # Options
//
//   - Limits.MaxPixels: the most pixels of an image. Default: 40 million.
//   - Limits.MaxBytes: the largest file. Default: 32 MiB.
//
// An image in memory takes up to 8 bytes per pixel, so raise Limits.MaxPixels only as far as the memory allows.
package picture
