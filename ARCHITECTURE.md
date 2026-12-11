# Japanese ID VLM Architecture

Docker Compose runs two services. The Go API manages uploads, document classification, field extraction, and JSON responses. Ollama runs GLM-OCR locally and returns recognized text for each image. The [document field inventory](docs/document-fields.md) defines field mappings, and the [README](README.md) lists the supported document types.

## Request flow

```mermaid
flowchart TD
    Client["Client"] --> API["Go API · Validate upload"]
    API --> Image["Decode and orient images"]
    Image --> Prep["Crop, resize, and encode OCR input"]
    Prep --> OCR["Ollama · GLM-OCR"]
    OCR --> Classifier["Identify document type, layout, and side"]
    Classifier --> Parser["Run document parser"]
    Image --> QR["Decode QR locally"]
    Classifier -. Eligible back image .-> QR
    Parser --> Merge["Match pages, normalize, and validate"]
    QR --> Merge
    Merge --> Output["Return structured JSON"]
```

1. Each request contains one document. Go detects the image format from the uploaded bytes and checks body size, page count, and decoded pixel count. It corrects image orientation, retains a full-resolution image for QR decoding, and prepares a separate image for OCR.
2. The OCR client sends one image at a time to Ollama's `POST /api/chat` endpoint. It puts the Base64 image in `messages[].images`, uses GLM-OCR's `Text Recognition:` prompt, and sets `stream: false`. The Go service associates each OCR result with its input page. See the [GLM-OCR model page](https://ollama.com/library/glm-ocr) and [Ollama Chat API](https://docs.ollama.com/api/chat).
3. Go identifies document type, layout, and side from visible titles, labels, and layout clues. Client-supplied type and side values are hints. Conflicts trigger review. Unidentified documents use `unknown`. When the type is known but the layout is ambiguous, the parser extracts fields with sufficient evidence.
4. The document parser collects candidate values from labels and nearby lines, preserving page and side provenance. If repeated labels are ambiguous in full-page OCR, the parser may request OCR for a field region on a known layout. Additional calls count toward the same request deadline and inference budget.
5. Go assigns candidates to the appropriate person, merges page results, normalizes Japanese era dates, and validates field formats. Card expiry, period-of-stay expiry, and electronic certificate expiry each have their own field. For multi-person records, the parser assigns values using person-level sections and flags ambiguous assignments for review.

## Image preprocessing

| Step | Default behavior |
|---|---|
| Decode and orient | Read image dimensions and enforce pixel limits before full decode. Apply EXIF orientation where available. Retain the correctly oriented, full-resolution image within those limits for QR decoding. |
| Crop and resize | Crop surrounding background when the document boundary is reliable. Leave margins so edge fields remain in view. Preserve the aspect ratio and avoid upscaling. Evaluate a configurable initial long-edge cap of 1,600 px for single cards. Use a separate budget for dense pages and crop specific fields when whole-page scaling makes small text unreadable. |
| Compress | Encode photo-like color inputs as JPEG with a configurable starting quality of 85. Use PNG when lossless encoding preserves useful detail. Apply a separate encoded-byte limit before Base64 conversion and avoid repeated lossy encoding. |
| Grayscale | Use color for the first pass where stamps, colored text, or layout cues matter. Use grayscale for predominantly monochrome layouts after fixture validation, or for selected low-contrast regions during a fallback pass. |

Configure image limits and encoding settings independently of the OCR model. Resize to reduce the pixels sent for inference, and compress to reduce transfer bytes. Benchmark each change on the same set of card photos and dense pages. Record encoded bytes, preprocessing time, OCR time, end-to-end latency, and field accuracy. Include small Japanese text, pale stamps, glare, blur, and shadows. Use field accuracy to decide when grayscale helps.

## Document types and layouts

| Document | `document.type` | Routing |
|---|---|---|
| Legacy Residence Card (在留カード) | `residence_card` | `layout_version=legacy`. Extract period of stay, permission type, permission date, and issue date from the printed fields. |
| New Residence Card (在留カード) | `residence_card` | `layout_version=2026_06`. Mark those four fields `not_present` on the visible layout. Continue extracting the printed period-of-stay expiry. |
| Specified Residence Card (特定在留カード) | `specified_residence_card` | Reuse the new layout's shared parsing rules. Handle printed aliases and the personal number on the back as applicable. |
| My Number Card (個人番号カード) | `my_number_card` | Use a dedicated parser. Resolve the primary number through the personal-number extraction flow. |

A layout date alone leaves the classification between the new Residence Card and the Specified Residence Card unresolved. Register parsers by document type and layout, with shared date, name, and address normalization. See the Immigration Services Agency's [layout comparison](https://www.moj.go.jp/isa/content/001472761.pdf#page=1) and [Specified Residence Card FAQ](https://www.moj.go.jp/isa/tokutei).

## Personal numbers and page matching

- Deployment configuration controls personal-number extraction and defaults to disabled. When enabled, Go runs the layout-specific number reader on eligible inputs. A front-only My Number Card request returns both number fields with the `not_provided` status.
- For the My Number Card, Go decodes the designated QR code on the back. It accepts verified payload formats and checks the 12-digit value and check digit. Go compares the QR value with OCR from the printed number field. If QR decoding or validation fails, a validated printed number can serve as a fallback and requires review. A validated QR value that differs from a clearly readable printed number sets both public values to `null` with status `conflict`.
- Before merging the front and back, compare readable names, dates of birth, or other comparable identifiers. Evidence of different cardholders stops the merge. With insufficient evidence, retain the unresolved page association and withhold the unconfirmed number-to-person binding.
- `persons[i].my_number` holds the resolved field. For the My Number Card, derive `document.number` from that same field after applying the response's redaction policy. This keeps the value, source, and status identical. For the Specified Residence Card, use the residence card number as `document.number` and store the personal number separately. For residence certificates, bind each personal number to the corresponding person.
- Keep raw OCR and QR payloads in memory during extraction. Limit responses to the schema fields and use stable error codes in logs and error responses.

## HTTP API and data contract

The repository root [OpenAPI contract](openapi.yaml) defines the first milestone API and its JSON Schema components. Requests accept one or two images per document. The first milestone covers My Number Cards and ordinary Residence Cards in both layouts. The other document types remain in the field inventory.

| Endpoint | Contract |
|---|---|
| `POST /v1/extract` | Process one document synchronously. Send repeated `images` parts as `multipart/form-data` in page order. The optional `sides` field is a JSON array with one `front`, `back`, or `unknown` value per image. The optional `document_type` field provides a classification hint. Initial formats are JPEG and PNG. |
| `GET /healthz` | Report whether the Go process is alive. |
| `GET /readyz` | Verify that Ollama is reachable and the configured model is installed. A deployment smoke test verifies inference. |

Responses contain `schema_version`, `document`, `persons`, `extensions`, and `metadata`. Go structs with `json` tags define serialization. Contract tests validate serialized responses against the OpenAPI schemas. Each document type has a dedicated Go type for `extensions`. The initial API returns detailed fields with value, status, source, and page where applicable.

Return `200` for successfully processed requests, including unknown types or unreadable fields, with field statuses and `metadata.needs_review` as applicable. Return `400` for invalid requests, `413` for body or pixel limits, `415` for unsupported formats, `503` for temporary unavailability or a full inference queue, and `504` when inference exceeds the deadline. Error responses include a request ID and a stable error code.

## Go packages

```text
cmd/server/         Load configuration, wire dependencies, and start HTTP
internal/api/       Handle HTTP routes, upload limits, and responses
internal/extract/   Orchestrate OCR, classification, parsing, and page merging
internal/ocr/       Define the OCR interface and Ollama HTTP client
internal/imageio/   Decode, orient, crop, resize, and encode OCR inputs
internal/document/  Classify documents and run document-specific parsers
internal/mynumber/  Decode QR, validate personal numbers, and resolve sources
internal/schema/    Define field types, normalization, and result validation
openapi.yaml       Define HTTP operations and public response schemas
testdata/           Store synthetic or sanitized fixtures
```

The API calls the extraction workflow, and the workflow uses the OCR interface. Test parsers with recorded fixture text and test HTTP behavior with a fake OCR client. Use the Compose deployment to check inference and field accuracy on representative images.

## Docker deployment

- Publish the Go API on the host loopback interface by default. Go reaches Ollama at `http://ollama:11434` over the internal Compose network. Ollama joins only that network and stores models in a persistent volume. Pull images and populate the model volume during connected provisioning. For offline deployment, import the images and model volume before starting the services. See the [Ollama Docker documentation](https://docs.ollama.com/docker).
- Use CPU inference as the baseline and evaluate `glm-ocr:q8_0` first. Record the Ollama version, model identifier, field accuracy, latency, and peak memory before selecting deployment versions and concurrency limits.
- Start with one active inference request and a bounded queue. Apply a request deadline across all pages and OCR passes. Cancel the upstream HTTP request through Go's request context when the client disconnects. Stop accepting new work during shutdown.
- Process uploads and OCR results in memory. Use a size-limited multipart reader to keep uploaded images out of temporary files. Record operational metadata such as request ID, duration, result category, and error code.

## First milestone

1. Run the Compose services and submit JPEG and PNG images to the Go API. Verify end-to-end Ollama inference and validate responses against the JSON Schema.
2. Cover the My Number Card and both ordinary Residence Card layouts. The [first milestone fixture manifest](testdata/generated/first-milestone.json) defines the initial positive and number-resolution cases. Add back-only, ambiguous-layout, and mismatched-card tests as those behaviors are implemented.
3. Verify the printed layouts and actual QR payload format using authorized, sanitized fixtures. Use synthetic numbers to test leading zeros, check-digit validation, QR and OCR conflicts, source tracking, redaction, and matching values in the two My Number Card response fields.
4. Benchmark image size, encoding, and grayscale on the same CPU fixtures. Compare latency and field accuracy before selecting deployment defaults.
5. Extend coverage using the field inventory. Define input and acceptance criteria separately for PDFs, batch processing, and IC chip reads.

