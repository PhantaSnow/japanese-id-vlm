package service

import (
	"context"
	"image"
	"regexp"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.org/x/text/unicode/norm"
)

var numberRE = regexp.MustCompile(`^:?([0-9]{12})(?:[^0-9]|$)`)

func (p *page) qrPayload() string {
	if !p.qrRead {
		p.qr = readQR(p.image)
		p.qrRead = true
	}
	return p.qr
}

func printedNumber(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		line = strings.Trim(compact(line), "#*|")
		if line == "個人" && i+1 < len(lines) {
			i++
			line += strings.Trim(compact(lines[i]), "#*|")
		}
		s, found := strings.CutPrefix(line, "個人番号")
		if !found {
			continue
		}
		if match := numberRE.FindStringSubmatch(s); match != nil {
			return match[1]
		}
		if (s == "" || s == ":") && i+1 < len(lines) {
			if match := numberRE.FindStringSubmatch(compact(lines[i+1])); match != nil {
				return match[1]
			}
		}
	}
	return ""
}

func validMyNumber(s string) bool {
	if len(s) != 12 {
		return false
	}
	total := 0
	for i := 0; i < 12; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	for i := 0; i < 11; i++ {
		total += int(s[10-i]-'0') * (i%6 + 2)
	}
	check := 0
	if remainder := total % 11; remainder > 1 {
		check = 11 - remainder
	}
	return check == int(s[11]-'0')
}

func readQR(img image.Image) string {
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return ""
	}
	reader := qrcode.NewQRCodeReader()
	result, err := reader.Decode(bitmap, map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_TRY_HARDER: true})
	if err == nil {
		return result.GetText()
	}
	return ""
}

func resolveNumber(back *page, result *extraction) field {
	qr, printed := back.qrPayload(), printedNumber(back.text)
	if validMyNumber(qr) {
		if printed != "" && printed != qr {
			result.warn("my_number_source_conflict")
			return missing("conflict")
		}
		f := observed(qr, back)
		f.Source = "back_qr"
		return f
	}
	if validMyNumber(printed) {
		result.warn("my_number_ocr_fallback")
		return observed(printed, back)
	}
	result.warn("my_number_unresolved")
	if printed != "" || qr != "" {
		return missing("invalid")
	}
	return missing("unreadable")
}

func (a *API) recheckMyNumberHolder(ctx context.Context, pages []page) {
	var front, back *page
	for i := range pages {
		p := &pages[i]
		if p.kind != myNumberCard {
			return
		}
		switch p.side {
		case "front":
			front = p
		case "back":
			back = p
		}
	}
	if front == nil || back == nil || !validMyNumber(back.qrPayload()) {
		return
	}
	frontName, frontBirth := holderIdentity(front.text)
	backName, backBirth := holderIdentity(back.text)
	if frontName == "" || frontBirth == "" ||
		(sameHolderName(frontName, backName, frontBirth, backBirth) && frontBirth == backBirth) {
		return
	}
	crop, err := holderCrop(back.image)
	if err != nil {
		return
	}
	text, err := a.ocr.Recognize(ctx, crop)
	if err != nil {
		return
	}
	name, birth := holderIdentity(norm.NFKC.String(text))
	// Require exact agreement on both fields before trusting the second read.
	if sameHolderName(name, frontName, birth, frontBirth) && birth == frontBirth {
		back.reviewedName, back.reviewedBirth = name, birth
	}
}
