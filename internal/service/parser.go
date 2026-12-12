package service

import (
	"fmt"
	"image"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.org/x/text/unicode/norm"
)

const (
	myNumberCard  = "my_number_card"
	residenceCard = "residence_card"
)

type field struct {
	Value  *string `json:"value"`
	Status string  `json:"status"`
	Source string  `json:"source,omitempty"`
	Page   int     `json:"page,omitempty"`
	Side   string  `json:"side,omitempty"`
}

func missing(status string) field { return field{Status: status} }

func observed(value string, page *page) field {
	source := "page_ocr"
	if page.side == "front" || page.side == "back" {
		source = page.side + "_ocr"
	}
	return field{Value: &value, Status: "extracted", Page: page.index, Side: page.side, Source: source}
}

type page struct {
	index                       int
	sideHint, side, text, kind  string
	image                       image.Image
	reviewedName, reviewedBirth string
}

type document struct {
	Type       string  `json:"type"`
	Layout     *string `json:"layout_version"`
	Number     field   `json:"number"`
	IssuedDate field   `json:"issued_date"`
	ExpiryDate field   `json:"expiry_date"`
	Name       *field  `json:"name,omitempty"`
	Authority  *field  `json:"issuing_authority,omitempty"`
}

type person struct {
	Role        string           `json:"role"`
	MyNumber    field            `json:"my_number"`
	Name        map[string]field `json:"name,omitempty"`
	BirthDate   *field           `json:"birth_date,omitempty"`
	Sex         *field           `json:"sex,omitempty"`
	Nationality *field           `json:"nationality,omitempty"`
	Address     map[string]field `json:"address,omitempty"`
}

type metadata struct {
	RequestID      string   `json:"request_id"`
	Model          string   `json:"model"`
	ProcessingTime int64    `json:"processing_time_ms"`
	NeedsReview    bool     `json:"needs_review"`
	Warnings       []string `json:"warnings"`
}

type extraction struct {
	SchemaVersion string         `json:"schema_version"`
	Document      document       `json:"document"`
	Persons       []person       `json:"persons"`
	Extensions    map[string]any `json:"extensions"`
	Metadata      metadata       `json:"metadata"`
}

func (r *extraction) warn(code string) {
	for _, existing := range r.Metadata.Warnings {
		if existing == code {
			return
		}
	}
	r.Metadata.Warnings = append(r.Metadata.Warnings, code)
	r.Metadata.NeedsReview = true
}

func compact(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
}

func sameHolderName(left, right, leftBirth, rightBirth string) bool {
	left, right = compact(left), compact(right)
	if left == right {
		return true
	}
	// 畨 is a documented variant of 番. Require a matching birth date
	// when comparing the variant, and preserve the OCR spelling in output.
	return leftBirth != "" && leftBirth == rightBirth &&
		strings.ReplaceAll(left, "畨", "番") == strings.ReplaceAll(right, "畨", "番")
}

func containsAny(text string, terms ...string) bool {
	for _, term := range terms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func classify(p *page) {
	p.text = norm.NFKC.String(p.text)
	text := compact(p.text)
	switch {
	case containsAny(text, "特定在留カード", "特別永住者証明書", "運転免許証", "旅券番号") ||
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
	}
}

func extractFields(pages []page, hint string, enabled bool) extraction {
	r := extraction{SchemaVersion: "1.0",
		Document: document{Type: "unknown", Number: missing("uncertain"), IssuedDate: missing("uncertain"), ExpiryDate: missing("uncertain")},
		Persons:  []person{}, Extensions: map[string]any{}, Metadata: metadata{Warnings: []string{}}}
	kind := ""
	var front, back *page
	for i := range pages {
		p := &pages[i]
		classify(p)
		if p.kind != "" {
			if kind != "" && kind != p.kind {
				r.warn("document_type_conflict")
				return r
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
				return r
			}
			front = p
		case "back":
			if back != nil {
				r.warn("duplicate_document_side")
				return r
			}
			back = p
		default:
			r.warn("unknown_document_side")
		}
	}
	if kind != myNumberCard && kind != residenceCard {
		r.warn("unknown_document_type")
		return r
	}
	if hint != "" && hint != kind {
		r.warn("document_type_hint_conflict")
	}
	r.Document.Type = kind
	if front == nil {
		r.Document.ExpiryDate, r.Document.IssuedDate = missing("not_provided"), missing("not_provided")
	}
	holder := person{Role: "holder", MyNumber: missing("not_present")}
	var frontName, frontBirth, backName, backBirth string
	if front != nil {
		frontName, frontBirth = holderIdentity(front.text)
		readHolder(&holder, front, frontName, frontBirth)
	}
	if back != nil {
		backName, backBirth = holderIdentity(back.text)
		if back.reviewedName != "" && back.reviewedBirth != "" {
			backName, backBirth = back.reviewedName, back.reviewedBirth
		}
		if front == nil {
			readHolder(&holder, back, backName, backBirth)
		}
	}
	matched := front == nil || back == nil
	if !matched {
		nameComparable := frontName != "" && backName != ""
		birthComparable := frontBirth != "" && backBirth != ""
		switch {
		case (nameComparable && !sameHolderName(frontName, backName, frontBirth, backBirth)) || (birthComparable && frontBirth != backBirth):
			r.warn("holder_mismatch")
		case nameComparable || birthComparable:
			matched = true
		default:
			r.warn("holder_match_unconfirmed")
		}
	}
	hasHolder := len(holder.Name) > 0 || holder.BirthDate != nil
	if kind == myNumberCard {
		r.Document.Name = documentName(documentTypes[kind].Title, front, back)
		if front != nil {
			r.Document.IssuedDate = missing("not_present")
			r.Document.ExpiryDate = printedExpiry(front.text, front)
			if value := dateAfter(front.text, "電子証明書有効期限", "電子証明書の有効期限"); value != "" {
				r.Extensions["electronic_certificate_expiry"] = observed(value, front)
			}
		}
		switch {
		case !enabled:
			holder.MyNumber = missing("redacted")
		case back == nil:
			holder.MyNumber = missing("not_provided")
		case !matched || !hasHolder:
			holder.MyNumber = missing("uncertain")
			r.warn("my_number_holder_unconfirmed")
		default:
			holder.MyNumber = resolveNumber(back, &r)
		}
		r.Document.Number = holder.MyNumber
	} else {
		r.Document.Name = documentName(documentTypes[kind].Title, front, back)
		readResidence(&r, front)
		if matched && back != nil {
			if permission := valueAfter(back.text, "資格外活動許可欄", "資格外活動許可"); permission != "" {
				r.Extensions["outside_activity_permission"] = observed(permission, back)
			}
		}
	}
	if hasHolder {
		r.Persons = append(r.Persons, holder)
	}
	// Keep successful but incomplete results visible to callers.
	if r.Document.Number.Status == "unreadable" || r.Document.ExpiryDate.Status == "unreadable" {
		r.warn("document_fields_unreadable")
	}
	return r
}

func documentName(value string, front, back *page) *field {
	if front == nil {
		front = back
	}
	if front == nil {
		return nil
	}
	result := observed(value, front)
	return &result
}

func readResidence(r *extraction, front *page) {
	for _, key := range []string{"period_of_stay", "period_of_stay_expiry", "permission_type", "permission_date"} {
		r.Extensions[key] = missing("not_provided")
	}
	r.Document.Number = missing("not_provided")
	if front == nil {
		return
	}
	text := front.text
	stay, period := parseStay(text)
	issued := dateAfter(text, "交付年月日", "交付日")
	permissionDate := dateAfter(text, "許可年月日")
	permissionType := valueAfter(text, "許可の種類", "許可種類")
	switch {
	case containsAny(compact(text), "在留期間満了日", "在留期間の満了日", "THEEXPIRYDATEOFTHEPERIODOFSTAY") && period == "" && issued == "" && permissionDate == "" && permissionType == "":
		layout := "2026_06"
		r.Document.Layout = &layout
		r.Document.IssuedDate = missing("not_present")
		for _, key := range []string{"period_of_stay", "permission_date", "permission_type"} {
			r.Extensions[key] = missing("not_present")
		}
	default:
		if period != "" || issued != "" || permissionDate != "" || permissionType != "" {
			layout := "legacy"
			r.Document.Layout = &layout
		} else {
			r.warn("residence_layout_unknown")
		}
		r.Document.IssuedDate = readField(issued, front)
		r.Extensions["period_of_stay"] = readField(period, front)
		r.Extensions["permission_date"] = readField(permissionDate, front)
		r.Extensions["permission_type"] = readField(permissionType, front)
	}
	r.Extensions["period_of_stay_expiry"] = readField(stay, front)
	if s := valueAfter(text, "在留資格"); s != "" {
		r.Extensions["residence_status"] = observed(s, front)
	}
	// Prefer explicit text over an OCR region that may include multiple labels.
	for _, restriction := range []string{"在留資格に基づく就労活動のみ可", "就労不可", "就労制限なし"} {
		if strings.Contains(compact(text), restriction) {
			r.Extensions["work_restriction"] = observed(restriction, front)
			break
		}
	}
	r.Document.Number = readField(residenceNumber.FindString(compact(text)), front)
	r.Document.ExpiryDate = printedExpiry(text, front)
}

func readField(value string, p *page) field {
	if value == "" {
		return missing("unreadable")
	}
	return observed(value, p)
}

var (
	residenceNumber = regexp.MustCompile(`[A-Z]{2}[0-9]{8}[A-Z]{2}`)
	datePattern     = `(?:(令和|平成|昭和|大正)(元|[0-9]{1,2})|([0-9]{4}))[年./-]([0-9]{1,2})[月./-]([0-9]{1,2})日?`
	dateRE          = regexp.MustCompile(datePattern)
	expiryRE        = regexp.MustCompile(datePattern + `(?:まで)?有効`)
	stayPeriod      = regexp.MustCompile(`[0-9]{1,2}年(?:[0-9]{1,2}(?:ヶ|ケ|か|カ|箇)?月)?`)
	numberRE        = regexp.MustCompile(`^:?([0-9]{12})(?:[^0-9]|$)`)
	birthRE         = regexp.MustCompile(datePattern + `生`)
)

func firstDate(s string) string { return dateValue(dateRE.FindStringSubmatch(compact(s))) }

func dateValue(m []string) string {
	if len(m) < 6 {
		return ""
	}
	year, _ := strconv.Atoi(m[3])
	month, _ := strconv.Atoi(m[4])
	day, _ := strconv.Atoi(m[5])
	if m[1] != "" {
		n, _ := strconv.Atoi(m[2])
		if m[2] == "元" {
			n = 1
		}
		if n < 1 {
			return ""
		}
		year = map[string]int{"令和": 2018, "平成": 1988, "昭和": 1925, "大正": 1911}[m[1]] + n
	}
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if year < 1800 || d.Month() != time.Month(month) || d.Day() != day {
		return ""
	}
	// Reject dates outside the named era.
	if m[1] != "" {
		bounds := map[string][2]string{
			"令和": {"2019-05-01", ""}, "平成": {"1989-01-08", "2019-04-30"},
			"昭和": {"1926-12-25", "1989-01-07"}, "大正": {"1912-07-30", "1926-12-24"},
		}[m[1]]
		formatted := d.Format(time.DateOnly)
		if formatted < bounds[0] || (bounds[1] != "" && formatted > bounds[1]) {
			return ""
		}
	}
	return fmt.Sprintf("%04d-%02d-%02d", year, month, day)
}

func printedExpiry(text string, p *page) field {
	for _, m := range expiryRE.FindAllStringSubmatch(compact(text), -1) {
		if value := dateValue(m); value != "" {
			return observed(value, p)
		}
	}
	return readField(dateAfter(text, "カード有効期限", "カードの有効期間", "有効期間", "有効期限"), p)
}

func dateAfter(text string, labels ...string) string {
	for _, label := range labels {
		if tail := valueAfter(text, label); tail != "" {
			if date := firstDate(tail); date != "" {
				return date
			}
		}
	}
	return ""
}

func parseStay(text string) (string, string) {
	if s := valueAfter(text, "在留期間満了日", "在留期間の満了日"); s != "" {
		return firstDate(s), ""
	}
	region := valueAfter(text, "在留期間(満了日)", "在留期間")
	if firstDate(region) == "" {
		// OCR may move the date below several bilingual table headings.
		span := compact(text)
		for _, label := range []string{"在留期間(満了日)", "PERIODOFSTAY(DATEOFEXPIRATION)"} {
			_, tail, ok := strings.Cut(span, label)
			if ok {
				tail, _, _ = strings.Cut(tail, "許可の種類")
				tail, _, _ = strings.Cut(tail, "許可年月日")
				if len([]rune(tail)) <= 120 && firstDate(tail) != "" {
					region = tail
					break
				}
			}
		}
	}
	stay := firstDate(region)
	if j := dateRE.FindStringIndex(compact(region)); j != nil {
		region = compact(region)[:j[0]]
	}
	return stay, stayPeriod.FindString(region)
}

var labelBoundary = regexp.MustCompile(`生年月日|性別|国籍[・･]?地域|住所|住居地|在留資格|在留期間(?:\(満了日\)|の?満了日)|許可の種類|許可年月日|交付年月日|氏名|有効期限|有効期間|電子証明書`)
var labelNoise = regexp.MustCompile(`(?i)^(?:\(DATE OF EXPIRATION\)|PERIOD OF STAY|DATE OF BIRTH|NATIONALITY(?:/REGION)?|ADDRESS|NAME|NO\.|SEX|STATUS)[ :：]*`)

func valueAfter(text string, labels ...string) string {
	lines := strings.Split(text, "\n")
	for _, label := range labels {
		for i, line := range lines {
			at := strings.Index(line, label)
			if at < 0 {
				continue
			}
			s := strings.Trim(line[at+len(label):], " \t:：|#*「」")
			s = labelNoise.ReplaceAllString(s, "")
			for next := i + 1; s == "" && next < len(lines) && next <= i+2; next++ {
				s = labelNoise.ReplaceAllString(strings.Trim(lines[next], " \t:：|#*「」"), "")
			}
			if next := labelBoundary.FindStringIndex(s); next != nil {
				s = s[:next[0]]
			}
			if s = strings.Trim(s, " \t:：|#*「」"); s != "" {
				return s
			}
		}
	}
	return ""
}

func holderIdentity(text string) (string, string) {
	name := valueAfter(text, "氏名")
	if at := dateRE.FindStringIndex(name); at != nil {
		name = strings.TrimSpace(name[:at[0]])
	}
	birth := dateAfter(text, "生年月日")
	if birth == "" {
		birth = dateValue(birthRE.FindStringSubmatch(compact(text)))
	}
	return name, birth
}

func readHolder(holder *person, p *page, name, birth string) {
	if name != "" {
		holder.Name = map[string]field{"full": observed(name, p)}
	}
	if birth != "" {
		f := observed(birth, p)
		holder.BirthDate = &f
	}
	if value := valueAfter(p.text, "住所", "住居地"); value != "" {
		holder.Address = map[string]field{"full": observed(value, p)}
	}
	if value := valueAfter(p.text, "国籍・地域", "国籍"); value != "" {
		f := observed(value, p)
		holder.Nationality = &f
	}
	if value := valueAfter(p.text, "性別"); value != "" {
		f := observed(value, p)
		holder.Sex = &f
	}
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
	qr, printed := readQR(back.image), printedNumber(back.text)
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
