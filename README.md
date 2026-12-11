# Japanese ID VLM

A lightly micro service work on Docker.

A lightweight, CPU-friendly document parsing service powered by local vision language models, designed to extract structured JSON data from Japanese identity documents and official certificates.

## Target Documents

### Identity Documents

- [ ] Driver's License（運転免許証）
- [ ] Driving Record Certificate（運転経歴証明書）
- [ ] Health Insurance Eligibility Certificate（資格確認書）
- [ ] Residence Card（在留カード）
  - [ ] Legacy layout（旧様式、2026-06-13 and earlier）
  - [ ] New layout（新様式、2026-06-14 onward）
- [ ] Specified Residence Card（特定在留カード）
- [ ] Special Permanent Resident Certificate（特別永住者証明書）
- [ ] My Number Card（個人番号カード）
- [ ] Student ID Card（学生証）
- [ ] Passport（旅券）

### Official Certificates

- [ ] Family Register Certificate（戸籍謄本・抄本）
- [ ] Certificate of Residence（住民票の写し）
- [ ] Other Government-issued Documents（その他官公庁発行書類）

See the [document field inventory and number mapping](docs/document-fields.md) for the proposed extraction schema.

See the [architecture](ARCHITECTURE.md) and [OpenAPI contract](openapi.yaml) for the first milestone API.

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
