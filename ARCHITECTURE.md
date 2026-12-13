# Japanese ID VLM Architecture

The Go API accepts document photos and returns structured JSON. Qwen screens each image for document presence, type match, and photo quality. GLM-OCR reads the printed text. Go compares the two results, validates fields, and decides the HTTP response. Both models run locally through Ollama.

The implemented scope covers the My Number Card, the legacy and 2026 layouts of the ordinary Residence Card, and the fronts of Japanese university student IDs and driver's licenses. The [field inventory](docs/document-fields.md) tracks requirements for additional document types.

## Request flow

```mermaid
flowchart TD
    Client["Client"] --> Upload["Go · Validate and decode upload"]
    Upload --> Prep["Prepare model images"]
    Upload --> Original["Keep oriented full-resolution image"]
    Prep --> Screen["Qwen · Screen image"]
    Prep --> OCR["GLM-OCR · Read printed text"]
    Screen --> Decide["Go · Compare evidence and resolve type and side"]
    OCR --> Decide
    Decide -->|Confirmed rejection| Reject["422 · Error code"]
    Decide -->|Extract or review| Parse["Parse fields and check page association"]
    Original --> QR["Go · Decode eligible back-side QR"]
    Parse --> Merge["Normalize values and assemble response"]
    QR --> Merge
    Merge --> Output["200 · JSON with field statuses and review flag"]
```

1. One request contains one document and up to two JPEG or PNG images. Go checks the upload size and decoded dimensions, applies EXIF orientation, and prepares a separate image for the models. It retains the oriented, full-resolution image for eligible QR decoding.
2. Go dispatches the two model calls through Ollama's `POST /api/chat`. Each branch associates its outputs with the original page order. On a GPU deployment that can keep both models loaded, the branches run in parallel. Otherwise, Go can run them sequentially under the same request deadline. See the [Ollama Chat API](https://docs.ollama.com/api/chat).
3. Go resolves the document type, layout, and side. It attaches page and side provenance to extracted fields, converts Japanese era dates to ISO dates, and keeps document expiry, period-of-stay expiry, and electronic certificate expiry separate.

## Model responsibilities

| Component | Input and output |
|---|---|
| Qwen `qwen3-vl:2b-instruct` | Screens the image and returns structured answers for document presence, expected type match, blur, glare, and occlusion. Each answer can be uncertain. It does not transcribe field values. |
| `glm-ocr:q8_0` | Receives the image with the `Text Recognition:` prompt and returns printed text for the Go parsers. |
| Go | Uses OCR labels and corroborating fields for type and layout decisions. It checks page association, applies numbering and field rules, and builds the response. |

The Qwen prompt uses shared questions in English. Go adds the relevant front, back, and exclusion cues from the trusted [document definitions](internal/service/document_types.json). For example, the My Number Card definition includes its Japanese heading and explicitly distinguishes passport pages. The request's `expected_document_type` sets the strict type requirement. The optional `document_type` is a classification hint. When neither is provided, the screening branch can still report presence and quality, while type match remains uncertain.

A Qwen result is evidence for review. Invalid JSON, inconsistent answers, or an unavailable screening result are treated as uncertain. The OCR service does not certify that a document is genuine, detect a forged identity, or establish that a photo came from the original document.

## HTTP decisions

| Situation | Result |
|---|---|
| Supported document with reliable fields and no unresolved screening issue | `200`, with extracted fields |
| Blur, glare, occlusion, uncertain type, or disagreement between Qwen and reliable OCR evidence | `200`, with reliable fields retained and `metadata.needs_review: true` |
| Qwen fails or times out but GLM-OCR completes within the request deadline | `200`, with reliable fields, a review flag, and a screening warning |
| OCR title and document-specific fields confirm a supported type different from `expected_document_type` | `422 document_type_mismatch` |
| OCR evidence confirms that all submitted pages contain unsupported document types | `422 unsupported_document_type` |
| Qwen reports no document, or OCR returns no text | `200` with review. Reserve `422 no_document_detected` until no-document detection is validated independently. |

An unusable second image is excluded from page merging. Go can return reliable fields from the first image and indicate that the relevant side was unavailable. Conflicting document or holder evidence stops cross-page merging. A side hint alone cannot make a page eligible for number extraction.

The [OpenAPI contract](openapi.yaml) defines the multipart upload, JSON response, and error shape. `GET /healthz` checks the Go process. `GET /readyz` checks Ollama and the configured extraction model. An unavailable Qwen screening branch permits extraction with review. Keep the existing `400`, `413`, and `415` upload errors, `503` for an unavailable extraction model or a full inference queue, and `504` when extraction exceeds the request deadline. Error responses include a request ID and stable error code.

## Image handling and personal numbers

- Preserve color for the first model pass. Apply the upload and pixel limits before full decode. Downscale oversized OCR images without upscaling small images, and retain small, properly oriented JPEG or PNG inputs where possible. The current baseline uses a 1,600 px long-edge limit and JPEG quality 85 for re-encoding. Local grayscale re-reads may be used for an ambiguous field within the deadline.
- Enable personal-number extraction through deployment configuration. It defaults to disabled. On an eligible My Number Card back, Go checks the QR payload format and check digit. Use a valid printed OCR number as a fallback and flag it for review. When a valid QR number conflicts with the clearly read printed number, both number fields are `null` with status `conflict`.
- Compare readable holder evidence before merging sides. If the association cannot be confirmed, withhold the unconfirmed number-to-holder binding. With extraction enabled, a front-only My Number Card returns `not_provided` for both number fields. Derive `document.number` and `persons[i].my_number` from the same resolved field after applying the deployment policy. An ordinary Residence Card uses its residence card number as `document.number`.
- Keep uploaded images, raw OCR text, and QR payloads in memory. Logs contain request IDs, timing, status, and reason codes.

## Docker deployment and concurrency

Docker Compose runs the Go API and one Ollama service. The API is published on the host loopback interface. Ollama lives on the internal inference network and keeps both model files in a persistent volume. Download models during connected provisioning, then run with the regular private network configuration. The optional [GPU override](compose.gpu.yaml) gives Ollama access to an NVIDIA GPU. See the [run instructions](README.md#run-the-api).

- For the GPU parallel deployment, set `OLLAMA_MAX_LOADED_MODELS=2` and retain `OLLAMA_NUM_PARALLEL=1`. Verify that both models stay on the GPU under load. If memory forces model eviction or queueing, use sequential mode and keep the same response rules. GPU acceleration alone does not guarantee concurrent model residency. See [Ollama concurrency behavior](https://docs.ollama.com/faq#how-does-ollama-handle-concurrent-requests).
- Start with one active upload and two queued uploads. One active upload can use both model branches. Use a shared request deadline with bounded work for Qwen so screening cannot consume the entire extraction budget. Propagate cancellation to both branches and stop accepting new uploads during shutdown.
- Compare serial and parallel runs using the same images and model versions. Record cold and warm latency, end-to-end p95, extraction and screening time, GPU memory, and model residency. Enable parallel mode for a deployment once measurements show a benefit with its available memory.

## Implementation status and acceptance

The Go upload API, GLM-OCR extraction, local QR logic, document definitions, and NVIDIA GPU override are implemented. The Qwen screening branch, parallel dispatch, strict type matching, and new `422` responses are architecture decisions awaiting implementation. The current Compose configuration keeps one model loaded.

- Keep the [nine existing contract fixtures](testdata/generated/first-milestone.json) passing. Cover both ordinary Residence Card layouts, My Number Card number resolution, page association, and field provenance.
- Add HTTP cases for known wrong types, unsupported types, an ordinary scene, blurred and obstructed cards, contradictory Qwen answers, missing screening results, and mixed pages.
- Run the same public and synthetic photos through sequential and parallel modes. Verify that the HTTP decisions agree and that screening does not drop reliable fields. Use public or synthetic fixtures in the repository. The current QR cases validate decoding and check-digit handling on synthetic payloads. Confirm payload formats on authorized issued-card samples separately.
