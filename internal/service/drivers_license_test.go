package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDriversLicenseUpload(t *testing.T) {
	const front = "氏名 日本 花子 昭和61年 5月 1日生\n住所 東京都千代田区霞が関2-1-2\n交付 令和01年05月07日 12345\n2024年(令和06年)06月01日まで有効\n免許の 眼鏡等\n条件等\n番号\n第 0123 4567 8900 号\n種類\n東京都公安委員会"
	const back = "備考\n免許証の記載事項の変更\n住所 新住所\n臓器提供意思表示保護シール"
	for _, tc := range []struct {
		name string
		ocr  []string
		want map[string]any
	}{
		{"front without vertical title", []string{front}, map[string]any{
			"document.type": driversLicense, "document.number.value": "012345678900", "document.issued_date.value": "2019-05-07",
			"document.expiry_date.value": "2024-06-01", "document.issuing_authority.value": "東京都公安委員会",
			"persons[0].birth_date.value": "1986-05-01", "persons[0].name.full.value": "日本 花子", "persons[0].my_number.status": "not_present",
			"extensions.conditions.value": "眼鏡等", "metadata.needs_review": false,
		}},
		{"front and reverse", []string{front, back}, map[string]any{
			"document.number.value": "012345678900", "persons[0].address.full.value": "東京都千代田区霞が関2-1-2",
			"metadata.needs_review": true,
		}},
		{"projected Heisei expiration", []string{"氏名 日本 花子 昭和40年3月12日生\n住所 東京都千代田区\n交付 平成29年3月12日 12345\n平成34年04月12日まで有効\n免許の条件等\n第012345678900号\n運転免許証"}, map[string]any{
			"document.expiry_date.value": "2022-04-12", "document.number.value": "012345678900",
		}},
		{"reverse only", []string{back}, map[string]any{
			"document.type": driversLicense, "document.number.status": "not_provided", "metadata.needs_review": true,
		}},
		{"record certificate", []string{"運転経歴証明書\n" + front}, map[string]any{
			"document.type": "unknown", "document.number.value": nil,
		}},
		{"application", []string{"運転免許証再交付申請\n交付\n公安委員会\n免許の条件等"}, map[string]any{
			"document.type": "unknown", "document.number.value": nil,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			images := make([][]byte, len(tc.ocr))
			for i := range images {
				images[i] = fixture(t, "cards/drivers-license-front-window-light.jpg")
			}
			api := NewAPI(&testOCR{text: tc.ocr}, "test", 10*time.Second, true)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, makeUpload(t, images, nil, driversLicense))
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
