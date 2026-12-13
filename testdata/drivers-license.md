# Driver's license samples

`drivers_license` extracts the printed front of a standard Japanese driver's license. It returns the twelve-digit license number, holder details, issuance and expiry dates, issuing authority when legible, and a printed condition when readable. Uploading the reverse along with the front preserves the front result and adds `drivers_license_reverse_not_extracted` for review. Reverse-side changes and vehicle class permissions require review of the card.

| Sample | Verified locally through Docker |
| --- | --- |
| [National Police Agency front specimen](official/drivers-license-specimen-front.png) | Number and dual Gregorian/era expiry matched. Source is the [National Police Agency front photo](https://www.npa.go.jp/policies/application/license_renewal/img/license.jpg). |
| [MLIT front specimen](official/drivers-license-mlit-front.png) | Number and forward-printed Heisei expiry matched. Source is the [MLIT IC card guide, page 5](https://www.mlit.go.jp/common/001256157.pdf#page=5). |
| [Shiga 2012 front and reverse photo](https://commons.wikimedia.org/wiki/File:Driver%27sLicenseJAPAN2012.jpg) | The original photos appear on one page. The front was cropped for a local run. The printed number and expiry matched. |
| [NPA photo with window lighting](generated/cards/drivers-license-front-window-light.jpg) | Number and expiry matched under the simulated lighting. |
| Authorized private phone photos | The front and the paired upload returned a number, holder name, birth date, address, issue date, and expiry. These values were checked for presence. The sideways reverse was recognized on its own after rotating it upright. The private photos are kept outside the fixtures. |

For another official front and reverse reference, see the [Consulate-General of Japan in Seattle specimen sheet, page 2](https://www.seattle.us.emb-japan.go.jp/files/100206947.pdf#page=2). The [official specimen index](official/README.md) documents the images bundled here.

```powershell
curl.exe --fail-with-body -F 'images=@testdata/official/drivers-license-specimen-front.png' -F 'document_type=drivers_license' http://127.0.0.1:8080/v1/extract
```

In one warm Docker run with `glm-ocr:q8_0` on an RTX 4060 Ti, the public fronts took 0.79–1.22 s per request. The private front took 1.31 s and the two-image request took 1.92 s.
