package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStudentIDUpload(t *testing.T) {
	const front = "東西大学\n学生証\n学籍番号 ００Ａ-012\n氏名 見本 花子\n生年月日 平成18年5月7日\n発行日 令和7年4月1日\n有効期限は裏面記載\n経済学部 経営学科"
	const back = "取り扱い上の注意\nEdy番号 3001 0167 0012 6936\n有効期限 2029年3月31日"
	for _, tc := range []struct {
		name string
		ocr  []string
		want map[string]any
	}{
		{"front", []string{front}, map[string]any{
			"document.type": studentID, "document.number.value": "00A-012", "document.number.source": "front_ocr",
			"document.issuing_authority.value": "東西大学", "document.issued_date.value": "2025-04-01",
			"document.expiry_date.status": "not_provided", "extensions.faculty.value": "経済学部", "extensions.department.value": "経営学科",
			"persons[0].name.full.value": "見本 花子", "persons[0].birth_date.value": "2006-05-07", "persons[0].my_number.status": "not_present",
		}},
		{"two sides", []string{front, back}, map[string]any{
			"document.number.value": "00A-012", "document.expiry_date.status": "not_provided", "metadata.needs_review": true,
		}},
		{"masked number", []string{"東西大学\n学生証\n学籍番号 ●●●\nコード 10002\n氏名 ●●\n有効期限 2030年3月31日"}, map[string]any{
			"document.type": studentID, "document.number.status": "redacted", "document.number.value": nil, "document.expiry_date.value": "2030-03-31",
		}},
		{"auxiliary code", []string{"東西大学\n学生証\n学籍番号コード 10002\n氏名 見本 花子"}, map[string]any{
			"document.type": studentID, "document.number.value": nil, "metadata.needs_review": true,
		}},
		{"number alongside auxiliary code", []string{"東西大学\n学生証\n学籍番号コード 0101260123\n学籍番号 法26-123 (コード: 0101260123)\n氏名 見本 花子"}, map[string]any{
			"document.type": studentID, "document.number.value": "法26-123",
		}},
		{"application", []string{"東西大学\n学生証再発行交付願\n学籍番号 10002\n氏名 見本 花子"}, map[string]any{
			"document.type": "unknown", "document.number.value": nil, "metadata.needs_review": true,
		}},
		{"wrong type", []string{legacyOCR}, map[string]any{
			"document.type": residenceCard, "metadata.needs_review": true,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := make([][]byte, len(tc.ocr))
			for i := range images {
				images[i] = fixture(t, "cards/student-id-front-handheld.jpg")
			}
			api := NewAPI(&testOCR{text: tc.ocr}, "test", 10*time.Second, true)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, makeUpload(t, images, nil, studentID))
			if w.Code != http.StatusOK {
				t.Fatalf("unexpected response %d: %s", w.Code, w.Body)
			}
			var result any
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			for path, want := range tc.want {
				if got, ok := lookup(result, path); !ok || got != want {
					t.Errorf("%s = %v (present %v), want %v", path, got, ok, want)
				}
			}
		})
	}
}
