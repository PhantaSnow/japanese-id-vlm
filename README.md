# Japanese ID VLM

A lightly micro service work on Docker.

A lightweight, CPU-friendly document parsing service powered by local vision language models, designed to extract structured JSON data from Japanese identity documents and official certificates.

## Target Documents

### Identity Documents

- [ ] Driver's License（運転免許証）
- [ ] Driving Record Certificate（運転経歴証明書）
- [ ] Health Insurance Eligibility Certificate（資格確認書）
- [X] Residence Card（在留カード）
  - [X] Legacy layout（旧様式、2026-06-13 and earlier）
  - [ ] New layout（新様式、2026-06-14 onward）
- [ ] Specified Residence Card（特定在留カード）
- [ ] Special Permanent Resident Certificate（特別永住者証明書）
- [X] My Number Card（個人番号カード）
- [ ] Student ID Card（学生証）
- [ ] Passport（旅券）

### Official Certificates

- [ ] Family Register Certificate（戸籍謄本・抄本）
- [ ] Certificate of Residence（住民票の写し）
- [ ] Other Government-issued Documents（その他官公庁発行書類）

See the [document field inventory and number mapping](docs/document-fields.md) for the proposed extraction schema.

See the [architecture](ARCHITECTURE.md) and [OpenAPI contract](openapi.yaml) for the first milestone API.

## Run the API

Prerequisites are a running Docker engine and Docker Compose. The initial parser
supports the My Number Card and both ordinary Residence Card layouts.

Provision the model once with network access. Wait for Ollama to start before
running the pull command.

```text
docker compose -f compose.yaml -f compose.provision.yaml up -d ollama
docker compose exec ollama ollama pull glm-ocr:q8_0
docker compose -f compose.yaml -f compose.provision.yaml down
docker compose up -d --build
```

The provisioning override grants Ollama temporary network access. The normal
stack keeps Ollama on the internal inference network. The model stays in the
named volume when the stack stops. For an offline host, transfer the prebuilt
images and the populated model volume before starting the normal stack.

```powershell
Invoke-RestMethod http://127.0.0.1:8080/healthz
Invoke-RestMethod http://127.0.0.1:8080/readyz
curl.exe --fail-with-body -F 'images=@testdata/generated/residence/residence-card-new-front-low-light.jpg' -F 'images=@testdata/generated/residence/residence-card-new-back-low-light.jpg' -F 'document_type=residence_card' http://127.0.0.1:8080/v1/extract
```

Set `MY_NUMBER_ENABLED=true` in the Compose environment before starting or
recreating the API to enable personal-number extraction for authorized inputs.
The default is `false`. The parser accepts a 12-digit QR payload that passes the
check-digit calculation. The [milestone fixtures](testdata/generated/first-milestone.json)
include synthetic payloads and the published sample's URL QR. They do not
establish the QR format across actual issued cards.

The API returns `503` while Ollama or the model is unavailable. It permits one
active OCR request and two waiting requests. Configure the deadline with
`INFERENCE_TIMEOUT` (default `120s`) and model residency with
`OCR_KEEP_ALIVE` (default `5m`). If overriding `OCR_MODEL`, provision that
model in the shared volume before startup.

Run the contract fixture and HTTP behavior tests with `go test ./...`. A Go
toolchain is included in the Docker build. On Windows without local Go, run:

```powershell
docker run --rm --mount "type=bind,source=$((Get-Location).Path),target=/src" -w /src golang:1.26-alpine go test ./...
```

## Design Goals

- CPU-friendly inference
- Automatic document classification
- Document-specific JSON schemas
- Structured data extraction
- Multilingual text recognition
- REST API
- Docker-based deployment
- Fully offline processing
- Privacy-first architecture
