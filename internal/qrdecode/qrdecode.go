// Package qrdecode extracts the text payload of a QR code from an image file.
package qrdecode

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// DecodeFile reads a PNG, JPEG or GIF image and returns the text of the first
// QR code it can find. Screen captures of Google Authenticator's export QR
// codes are usually clean PNGs and decode quickly; for blurry photos the
// TRY_HARDER hint is enabled.
func DecodeFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return "", fmt.Errorf("cannot decode image %q: %w", path, err)
	}

	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", fmt.Errorf("cannot prepare image for QR decoding: %w", err)
	}

	hints := map[gozxing.DecodeHintType]interface{}{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}
	result, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		return "", fmt.Errorf("no QR code found in %q: %w", path, err)
	}
	return strings.TrimSpace(result.GetText()), nil
}
