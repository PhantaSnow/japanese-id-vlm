package service

import (
	"regexp"
	"strings"
)

var (
	studentTitle      = regexp.MustCompile(`(?im)^[\s#*|]*(?:学\s*生\s*証|STUDENT\s+ID(?:\s+CARD)?|学生身分証明書)(?:[\s*|:：]|$)`)
	studentSchoolJP   = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}ー]{2,}(?:短期大学部|短期大学|大学|高等専門学校|専門学校)`)
	studentSchoolEN   = regexp.MustCompile(`(?i)\b[A-Z][A-Z &.'-]*\s+(?:UNIVERSITY|COLLEGE)\b`)
	studentNumber     = regexp.MustCompile(`^(?:[A-Za-z0-9]+|[\p{Han}]{1,4}\s*[0-9]+)(?:[\-‐‑–−]\s*[A-Za-z0-9]+)*$`)
	studentNumberCode = regexp.MustCompile(`(?m)^\s*学籍番号\s*コード[^\r\n]*\r?$`)
	studentMasked     = regexp.MustCompile(`(?i)(?:[●○■□◯〇＊*×]|X{2,}|\bredacted\b)`)
	studentFaculty    = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}ー]+学部`)
	studentDepartment = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}ー]+学科`)
	studentNamePair   = regexp.MustCompile(`(?m)^([\p{Han}\p{Hiragana}\p{Katakana}ー]{1,12}[ \t]+[\p{Han}\p{Hiragana}\p{Katakana}ー]{1,12})[ \t]*\r?\n([A-Za-z][A-Za-z'-]+(?:[ \t]+[A-Za-z][A-Za-z'-]+){1,3})[ \t]*\r?$`)
)

var studentNumberLabels = []string{"学籍番号", "学生番号", "学生ID", "学生証番号", "Student ID No.", "ID No."}

func isStudentFront(text string) bool {
	if !studentTitle.MatchString(text) || containsAny(compact(text), "学生証再発行交付願", "学生証用写真", "在学証明書") {
		return false
	}
	return containsAny(compact(text), "学籍番号", "学生番号", "学生ID", "学生証番号") ||
		(studentSchool(text) != "" && containsAny(compact(text), "氏名", "生年月日", "IDNO."))
}

func studentSchool(text string) string {
	for _, school := range studentSchoolJP.FindAllString(text, -1) {
		if !containsAny(strings.TrimSuffix(school, "短期大学部"), "学部", "大学院", "学校法人") {
			return school
		}
	}
	return studentSchoolEN.FindString(text)
}

func readStudentID(r *extraction, front *page, extraPage bool) {
	text := front.text
	r.Document.Name = documentName(documentTypes[studentID].Title, front, nil)
	if school := studentSchool(text); school != "" {
		value := observed(school, front)
		r.Document.Authority = &value
	}
	readStudentNumber(r, front)
	r.Document.IssuedDate = studentDate(front, "交付年月日", "交付日", "発行年月日", "発行日", "Date of Issue")
	if r.Document.IssuedDate.Status == "not_present" {
		if date := suffixedStudentDate(text, "発行", "交付"); date != "" {
			r.Document.IssuedDate = observed(date, front)
		}
	}
	r.Document.ExpiryDate = studentDate(front, "有効期限", "有効年月日", "有効期間", "Date of Validity")
	if r.Document.ExpiryDate.Status != "extracted" && containsAny(compact(text), "裏面記載", "裏面に記載", "裏面表記", "裏面表示", "有効期限裏図記載") {
		r.Document.ExpiryDate = missing("not_provided")
	}
	department := studentDepartment.FindString(text)
	if _, tail, found := strings.Cut(department, "学部"); found {
		department = tail
	}
	for key, value := range map[string]string{
		"faculty": studentFaculty.FindString(text), "department": department,
	} {
		if value != "" {
			r.Extensions[key] = observed(value, front)
		}
	}
	name, latin := studentNames(text)
	birth := dateAfter(text, "生年月日", "Date of Birth")
	if birth == "" {
		// On cards with an unlabeled birth date, the 生 suffix appears in the
		// holder area, ahead of the validity information.
		holderArea, _, _ := strings.Cut(compact(text), "有効期限")
		birth = dateValue(birthRE.FindStringSubmatch(holderArea))
	}
	holder := person{Role: "holder", MyNumber: missing("not_present")}
	if name != "" {
		holder.Name = map[string]field{"full": observed(name, front)}
	}
	if latin != "" {
		if holder.Name == nil {
			holder.Name = make(map[string]field)
		}
		holder.Name["latin"] = observed(latin, front)
	}
	if birth != "" {
		value := observed(birth, front)
		holder.BirthDate = &value
	}
	if len(holder.Name) > 0 || holder.BirthDate != nil {
		r.Persons = append(r.Persons, holder)
	}
	if r.Document.Number.Status != "extracted" || r.Document.ExpiryDate.Status == "unreadable" {
		r.warn("document_fields_unreadable")
	}
	if extraPage {
		r.warn("student_id_back_not_supported")
	}
}

func studentNames(text string) (string, string) {
	var name, latin string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.ReplaceAll(line, "氏 名", "氏名"))
		switch {
		case strings.HasPrefix(line, "英文氏名"):
			latin = valueAfter(line, "英文氏名")
		case strings.HasPrefix(line, "氏名"):
			name = valueAfter(line, "氏名")
		}
	}
	if studentMasked.MatchString(name) {
		name = ""
	} else if name == "" && latin == "" {
		if pair := studentNamePair.FindStringSubmatch(text); len(pair) > 0 && !containsAny(pair[1], "大学", "学部", "学科", "学生証") {
			name, latin = pair[1], pair[2]
		}
	}
	if studentMasked.MatchString(latin) {
		latin = ""
	}
	if date := dateRE.FindStringIndex(name); date != nil {
		name = strings.TrimSpace(name[:date[0]])
	}
	return name, latin
}

func readStudentNumber(r *extraction, front *page) {
	r.Document.Number = missing("unreadable")
	text := strings.ReplaceAll(front.text, "学生 ID", "学生ID")
	text = studentNumberCode.ReplaceAllString(text, "")
	for _, label := range studentNumberLabels {
		value := valueAfter(text, label)
		if value == "" && !strings.Contains(text, label) {
			continue
		}
		if prefix, annotation, ok := strings.Cut(value, "("); ok && strings.HasPrefix(strings.TrimSpace(annotation), "コード") {
			value = strings.TrimSpace(prefix)
		}
		if studentMasked.MatchString(value) {
			r.Document.Number = missing("redacted")
		} else if studentNumber.MatchString(value) && strings.ContainsAny(value, "0123456789") {
			r.Document.Number = observed(strings.ReplaceAll(value, " ", ""), front)
		}
		return
	}
}

func studentDate(front *page, labels ...string) field {
	for _, line := range strings.Split(front.text, "\n") {
		for _, label := range labels {
			_, tail, found := strings.Cut(line, label)
			if found {
				if date := firstDate(tail); date != "" {
					return observed(date, front)
				}
				return missing("unreadable")
			}
		}
	}
	return missing("not_present")
}

func suffixedStudentDate(text string, suffixes ...string) string {
	for _, line := range strings.Split(text, "\n") {
		line = compact(line)
		for _, suffix := range suffixes {
			if strings.HasSuffix(line, suffix) {
				if date := firstDate(strings.TrimSuffix(line, suffix)); date != "" {
					return date
				}
			}
		}
	}
	return ""
}
