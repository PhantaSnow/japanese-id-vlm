# Simulated phone captures

The [first milestone manifest](first-milestone.json) defines nine cases. Start with two My Number Card pairs and both ordinary Residence Card layouts. The remaining cases exercise number extraction with a missing back, disabled extraction, OCR fallback, a source conflict, and an invalid printed number.

These JPEGs use the layout and printed content of public source images. They simulate handheld phone captures with textured tabletops, off-center framing, perspective, shadows, uneven exposure, and JPEG compression. Each fixture directory records its source and expected document type. The matching-number QR fixture explicitly replaces the specimen number and QR with test data.

Use a source with the full card or page layout and legible field labels. Full blank forms are useful for missing-value tests. Slide icons and abbreviated diagrams are excluded. Keep the card or page in frame and review the final JPEG at full size.

| Fixtures | Coverage |
|---|---|
| [Residence cards](residence/README.md) | Legacy and new Residence Card pairs, Specified Residence Card, Special Permanent Resident Certificate |
| [My Number Card](my-number/README.md) | Warm and dim front/back pairs with decodable specimen QR, plus a matching numeric QR fixture |
| [Other cards](cards/README.md) | Driver's license, driving record certificate, health insurance eligibility certificate, student ID |
| [Paper documents and passport](papers/README.md) | Family register, residence certificate, passport, tax payment certificate |

Use these images to exercise photo preprocessing and extraction across capture conditions. The [public source fixtures](../README.md) remain available for comparison. Use genuine handheld photos to measure accuracy in production conditions.
