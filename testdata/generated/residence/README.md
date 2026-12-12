# Residence card capture simulations

These JPEGs place public Immigration Services Agency specimens on simulated desktop surfaces. Perspective, contact shadows, uneven lighting, and JPEG compression approximate different phone capture conditions. The image content comes from the source pixels, with the printed fields and specimen markings left in place. See the [source notes](../../immigration-official/README.md) for attribution and reuse terms.

| Fixture | Expected type | Source and capture conditions |
|---|---|---|
| [Legacy residence card on a desk](residence-card-legacy-front-desk.jpg) | `residence_card` | [Legacy front](../../immigration-official/residence-card-legacy-front.png), slight perspective and warm overhead light |
| [Legacy residence card back on a desk](residence-card-legacy-back-desk.jpg) | `residence_card` | [Legacy back](../../immigration-official/residence-card-legacy-back.png), slight perspective and the same desk and light as the legacy front |
| [New residence card in low light](residence-card-new-front-low-light.jpg) | `residence_card` | [New front](../../immigration-official/residence-card-new-front.png), perspective and reduced exposure |
| [New residence card back in low light](residence-card-new-back-low-light.jpg) | `residence_card` | [New back](../../immigration-official/residence-card-new-back.png), perspective and the same desk and reduced exposure as the new front |
| [Specified residence card with glare](specified-residence-card-front-glare.jpg) | `specified_residence_card` | [Specified card front](../../immigration-official/specified-residence-card-front.png), off-center perspective and a gentle reflection |
| [Compressed special permanent resident certificate](special-permanent-resident-front-compressed.jpg) | `special_permanent_resident_certificate` | [New certificate front](../../immigration-official/special-permanent-resident-certificate-new-front.png), perspective and JPEG quality 69 |

Each image is 1200 × 900. Pair the legacy front with its matching back, and the new front with its matching back, for two-sided OCR. Both backs contain an address entry and permission notes. The legacy front shows a printed issue date. The new front separates card expiry from period-of-stay expiry. The specified card shows both document labels.

| Front-side fixture | Printed specimen number | Card validity date | Period-of-stay expiry |
|---|---|---|---|
| Legacy residence card | `AB12345678CD` | `2027-02-22` | `2027-02-22` |
| New residence card | `AB12345678CD` | `2030-07-01` | `2023-07-01` |
| Specified residence card | `AB12345678CD` | `2027-12-20` | `2027-12-20` |
| Special permanent resident certificate | `AB12345678CD` | `2036-04-01` | No printed field |
