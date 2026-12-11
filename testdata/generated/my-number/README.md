# Simulated My Number Card photos

| Front | Back | Simulated capture conditions |
|---|---|---|
| [Warm desk](front-warm-desk.jpg) | [Warm desk](back-warm-desk.jpg) | Wood-grain desk, angled framing, contact shadow, warm directional light |
| [Dim desk](front-dim-desk.jpg) | [Dim desk](back-dim-desk.jpg) | Reduced exposure, greater tilt, tighter framing, slight softness, stronger JPEG compression |

Both pairs use the [published Digital Agency specimens](../../myna-official/README.md). Expect `my_number_card`, with the front and back sides as listed. Both generated backs were decoded and matched the source QR payload. This specific specimen uses a URL in its QR code. Use it to test a readable QR with an unsupported payload.

The [matching-number back fixture](back-warm-desk-matching-test-number.jpg) replaces the specimen's QR and printed number with a synthetic value. The expected decoded text is `000000000000`, and the printed groups are `0000 0000 0000`. An independent ZXing decode of the final JPEG returned the exact 12-digit value, which passes the check-digit calculation. Use this fixture to test digit preservation and QR-to-print agreement. It does not establish the payload format or issuance of a real My Number Card.

The [first milestone manifest](../first-milestone.json) pairs the matching backs with the warm and dim fronts. The [dim matching back](back-dim-desk-matching-test-number.jpg) uses the synthetic number `000000000019` and exercises a nonzero check digit.

| Additional back | QR payload | Printed test number |
|---|---|---|
| [Conflicting sources](back-warm-desk-conflicting-test-number.jpg) | `000000000000` | `000000000019` |
| [OCR fallback](back-warm-desk-ocr-fallback.jpg) | Original URL | `000000000000` |
| [Invalid printed number](back-warm-desk.jpg) | Original URL | `123456789012`, which fails the check-digit calculation |
