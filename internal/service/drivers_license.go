package service

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	licenseNumber       = regexp.MustCompile(`(?:第\s*([0-9](?:[ \t]*[0-9]){11})\s*号|(?:免許証)?番号[ \t:：|]*(?:第[ \t]*)?([0-9](?:[ \t]*[0-9]){11})(?:\s*号|\b))`)
	licenseAuthority    = regexp.MustCompile(`(?:東京都|北海道|(?:大阪|京都)府|[\p{Han}]{2,4}県)?公安委員会`)
	licenseBirthTail    = regexp.MustCompile(`(?:令和|平成|昭和|大正|[0-9]{4}[年./-]).*$`)
	licenseDualYear     = regexp.MustCompile(`([0-9]{4})年?\((?:令和|平成|昭和|大正)(?:元|[0-9]{1,2})年?\)`)
	licenseHeiseiExpiry = regexp.MustCompile(`平成([0-9]{1,2})年([0-9]{1,2}月[0-9]{1,2}日)(?:まで)?有効`)
)

func isDriversLicenseFront(text string) bool {
	text = compact(text)
	if containsAny(text, "運転免許申請書", "運転免許証再交付申請", "運転経歴証明書") {
		return false
	}
	// OCR can skip the vertical title and split the conditions label.
	return strings.Contains(text, "交付") &&
		containsAny(text, "公安委員会", "運転免許証") &&
		(containsAny(text, "条件等", "免許の条件") ||
			(strings.Contains(text, "まで有効") && licenseNumber.MatchString(text)))
}

func isDriversLicenseBack(text string) bool {
	return containsAny(text, "臓器提供意思表示保護シール", "臓器提供意思表示欄保護シール") ||
		(containsAny(text, "備考", "記載事項の変更") && containsAny(text, "免許証", "臓器提供", "公安委員会", "提供意思表示"))
}

func readDriversLicense(r *extraction, front *page, hasReverse bool) {
	if hasReverse {
		r.warn("drivers_license_reverse_not_extracted")
	}
	if front == nil {
		r.Document.Number = missing("not_provided")
		r.Document.IssuedDate = missing("not_provided")
		r.Document.ExpiryDate = missing("not_provided")
		return
	}
	text := front.text
	r.Document.Name = documentName(documentTypes[driversLicense].Title, front, nil)
	r.Document.Number = missing("unreadable")
	if match := licenseNumber.FindStringSubmatch(text); len(match) > 0 {
		r.Document.Number = observed(compact(match[1]+match[2]), front)
	}
	r.Document.IssuedDate = readField(dateAfter(text, "交付年月日", "交付日", "交付"), front)
	r.Document.ExpiryDate = driversLicenseExpiry(front, r.Document.IssuedDate)
	if authority := licenseAuthority.FindString(compact(text)); authority != "" {
		value := observed(authority, front)
		r.Document.Authority = &value
	}
	if condition := licenseConditions(text); condition != "" {
		r.Extensions["conditions"] = observed(condition, front)
	}
	holderText := text
	if !strings.Contains(compact(holderText), "氏名") {
		holderText = strings.Replace(holderText, "姓名", "氏名", 1)
	}
	name, birth := holderIdentity(holderText)
	name = strings.TrimSpace(licenseBirthTail.ReplaceAllString(name, ""))
	holder := person{Role: "holder", MyNumber: missing("not_present")}
	readHolder(&holder, front, name, birth)
	if len(holder.Name) > 0 || holder.BirthDate != nil || len(holder.Address) > 0 {
		r.Persons = append(r.Persons, holder)
	}
	if r.Document.Number.Value == nil || r.Document.IssuedDate.Value == nil || r.Document.ExpiryDate.Value == nil || name == "" || birth == "" || len(holder.Address) == 0 {
		r.warn("document_fields_unreadable")
	}
}

func driversLicenseExpiry(front *page, issued field) field {
	text := licenseDualYear.ReplaceAllString(compact(front.text), `${1}年`)
	expiry := printedExpiry(text, front)
	if expiry.Value != nil || issued.Value == nil || *issued.Value >= "2019-05-01" {
		return expiry
	}
	// Licenses printed before the era change can project Heisei into a future
	// expiration year. Apply this interpretation to the printed expiry only.
	if m := licenseHeiseiExpiry.FindStringSubmatch(text); len(m) != 0 {
		year, _ := strconv.Atoi(m[1])
		date := firstDate(strconv.Itoa(1988+year) + "年" + m[2])
		if year >= 31 && date >= "2019-05-01" && date > *issued.Value {
			return observed(date, front)
		}
	}
	return expiry
}

func licenseConditions(text string) string {
	for _, line := range strings.Split(text, "\n") {
		for _, label := range []string{"免許の条件等", "免許の", "条件等"} {
			if tail, ok := strings.CutPrefix(strings.TrimSpace(line), label); ok {
				if tail = strings.Trim(tail, " :：|　"); tail != "" && tail != "条件等" {
					return tail
				}
				break
			}
		}
	}
	return ""
}
