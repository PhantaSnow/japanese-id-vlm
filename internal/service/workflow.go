package service

import (
	"context"
	"time"
)

func (a *API) process(ctx context.Context, in upload) (extraction, error) {
	pages := make([]page, len(in.images))
	for i, raw := range in.images {
		img, requestErr := decodeImage(raw)
		if requestErr != nil {
			return extraction{}, requestErr
		}
		pages[i] = page{index: i + 1, image: img}
		if len(in.sides) > 0 {
			pages[i].sideHint = in.sides[i]
		}
	}
	ready, stopProbe := context.WithTimeout(ctx, 2*time.Second)
	err := a.ocr.Ready(ready)
	stopProbe()
	if err != nil {
		return extraction{}, err
	}
	for i := range pages {
		img, err := ocrImage(pages[i].image, in.images[i])
		if err != nil {
			return extraction{}, badRequest("Could not prepare the image")
		}
		pages[i].text, err = a.ocr.Recognize(ctx, img)
		if err != nil {
			return extraction{}, err
		}
	}
	for i := range pages {
		classify(&pages[i])
	}
	if a.personalNumber && len(pages) == 2 {
		a.recheckMyNumberHolder(ctx, pages)
	}
	result := extractFields(pages, in.hint, a.personalNumber)
	return result, ctx.Err()
}
