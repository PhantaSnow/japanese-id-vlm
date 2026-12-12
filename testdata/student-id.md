# Student ID samples

The first release extracts the front of physical Japanese university student ID cards. Use the sample images below to test different print layouts and phone-photo conditions.

| Source | Input to the API | Observed with GLM-OCR |
| --- | --- | --- |
| [Doshisha University physical card photo](photo-scans/student-id-front-photo-redacted.png) | Repository image with the source's existing masks | School, faculty, department, and issue date matched. Name and student ID remained empty. Validity was marked `not_provided`. |
| [Sakushin Gakuin University handbook, PDF page 15](https://www.sakushin-u.ac.jp/common/sysfile/content_blocks/ID00003703binary2.pdf#page=15) | Two front specimens, rendered at 600 DPI and cropped separately | Both eight-digit IDs and birth dates matched. The university specimen's expiry matched. The junior college expiry day was misread. Issue dates were missed on both specimens. |
| [Osaka University of Economics and Law handbook, PDF page 13](https://www.keiho-u.ac.jp/life/applications/otsaen00000004ci-att/student-Information-booklet.pdf#page=13) | Front specimen, rendered at 200 DPI and cropped to the card | Student ID, school, both printed names, birth date, issue date, and expiry matched. OCR dropped a character from the faculty name. The reverse is useful as a separate check for unrelated payment numbers. |
| [Ritsumeikan University admissions guide, PDF page 5](https://www.ritsumei.ac.jp/applicants/manual/ugpr_18_ja.pdf#page=5) | Front specimen, rendered at 200 DPI and cropped to the card | School and hyphenated number matched. The expiry was marked `not_provided`. The sample holder name was missed. |
| [Kansai University card specimen](https://www.kansai-u.ac.jp/kancan/assets/img/studentlife/id/26img_01.jpg) | University JPEG as published | School and holder name matched. The masked number and dates remained empty. |

The university publisher images are linked for local testing. Keep their original sample markings and crop to the card boundary. The repository includes the Doshisha photograph under CC BY-SA 3.0 and a [handheld derivative](generated/cards/student-id-front-handheld.jpg) under the same license. The authorized private phone photo and its field values are kept outside the fixtures.

```powershell
curl.exe --fail-with-body -F 'images=@testdata/photo-scans/student-id-front-photo-redacted.png' -F 'document_type=student_id' http://127.0.0.1:8080/v1/extract
```

## Local performance

Docker Desktop with an RTX 4060 Ti ran `glm-ocr:q8_0` entirely on the GPU. The cold request after unloading the model took 7.93 s end to end. Twelve sequential warm requests across four public layouts took 0.56–0.98 s with a median of 0.65 s. The separate authorized phone photo took 1.71 s and returned a student ID, school, name, and birth date.

During the warm run, the highest sampled CPU use was 3.28% for the API and 113.79% for Ollama, using Docker's per-core scale. The highest sampled container memory was 20.15 MiB for the API and 1.87 GiB for Ollama. Ollama reported a 1.4 GB loaded model. System-wide GPU memory rose from 2,864 MiB with the model unloaded to a sampled maximum of 3,987 MiB. GPU utilization peaked at 94% in the sampled interval.
