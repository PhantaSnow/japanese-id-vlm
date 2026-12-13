package service

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

func classify(p *page) {
	p.text = norm.NFKC.String(p.text)
	text := compact(p.text)
	switch {
	case containsAny(text, "特定在留カード", "特別永住者証明書", "運転経歴証明書", "国際運転免許証", "旅券番号") ||
		(strings.Contains(text, "在留カード") && strings.Contains(text, "個人番号カード")):
		p.kind = "unsupported"
	case containsAny(text, "在留カード", "RESIDENCECARD"):
		p.kind, p.side = residenceCard, "front"
		if containsAny(text, "届出年月日", "資格外活動許可欄", "住居地記載欄") && !strings.Contains(text, "在留資格") {
			p.side = "back"
		}
	case containsAny(text, "拾得された", "法令で認められた", "マイナンバーカードコールセンター") ||
		(strings.Contains(text, "個人番号") && printedNumber(p.text) != ""):
		p.kind, p.side = myNumberCard, "back"
	case containsAny(text, "個人番号カード", "電子証明書の有効期限"):
		p.kind, p.side = myNumberCard, "front"
	case containsAny(text, "住居地記載欄", "届出年月日", "資格外活動許可欄"):
		p.kind, p.side = residenceCard, "back"
	case isStudentFront(p.text):
		p.kind, p.side = studentID, "front"
	case isDriversLicenseFront(p.text):
		p.kind, p.side = driversLicense, "front"
	case isDriversLicenseBack(text):
		p.kind, p.side = driversLicense, "back"
	}
}

func assignPages(pages []page, hint string, r *extraction) (string, *page, *page) {
	kind := ""
	var front, back *page
	for i := range pages {
		p := &pages[i]
		if p.kind != "" {
			if kind != "" && kind != p.kind {
				r.warn("document_type_conflict")
				return "", nil, nil
			}
			kind = p.kind
		}
		if p.side == "" {
			p.side = p.sideHint
		} else if p.sideHint != "" && p.sideHint != "unknown" && p.sideHint != p.side {
			r.warn("side_hint_conflict")
		}
		switch p.side {
		case "front":
			if front != nil {
				r.warn("duplicate_document_side")
				return "", nil, nil
			}
			front = p
		case "back":
			if back != nil {
				r.warn("duplicate_document_side")
				return "", nil, nil
			}
			back = p
		default:
			r.warn("unknown_document_side")
		}
	}
	if _, supported := documentTypes[kind]; !supported {
		r.warn("unknown_document_type")
		return "", nil, nil
	}
	if hint != "" && hint != kind {
		r.warn("document_type_hint_conflict")
	}
	return kind, front, back
}
