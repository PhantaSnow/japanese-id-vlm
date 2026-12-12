package service

import (
	"bytes"
	"image"
	"image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
)

func decodeImage(data []byte) (image.Image, *requestError) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if format != "jpeg" && format != "png" {
		return nil, &requestError{415, "unsupported_media_type", "Only JPEG and PNG images are supported"}
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, badRequest("Malformed image")
	}
	if cfg.Width > 20_000_000/cfg.Height {
		return nil, sizeError("Image exceeds the decoded pixel limit")
	}
	decoded, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, badRequest("Malformed image")
	}
	return decoded, nil
}

func ocrImage(img image.Image, original []byte) ([]byte, error) {
	if img.Bounds().Dx() > 1600 || img.Bounds().Dy() > 1600 {
		img = imaging.Fit(img, 1600, 1600, imaging.Lanczos)
	} else if len(original) <= 2<<20 &&
		(bytes.HasPrefix(original, []byte("\x89PNG\r\n\x1a\n")) ||
			(bytes.HasPrefix(original, []byte("\xff\xd8")) && !bytes.Contains(original, []byte("Exif\x00\x00")))) {
		// Preserve small, already oriented images and avoid a second lossy encode.
		return original, nil
	}
	var output bytes.Buffer
	err := jpeg.Encode(&output, img, &jpeg.Options{Quality: 85})
	return output.Bytes(), err
}

func holderCrop(img image.Image) ([]byte, error) {
	b := img.Bounds()
	// The identity text on the back is to the right of the chip and above
	// the printed notices. A loose crop tolerates margins in phone photos.
	r := image.Rect(b.Min.X+b.Dx()*16/100, b.Min.Y+b.Dy()*18/100,
		b.Min.X+b.Dx()*98/100, b.Min.Y+b.Dy()*78/100)
	region := imaging.Crop(img, r)
	region = imaging.AdjustContrast(imaging.Grayscale(region), 12)
	return ocrImage(region, nil)
}
