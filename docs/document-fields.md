# 日本证件字段清单与号码映射

调研日期 2026-12-12。本文是图像抽取的设计草案，覆盖 README 中的目标证件。字段按可见版面列出，实际出现与否取决于版本、签发机构、申请选项和输入页。样张没有覆盖所有变体。

## 通用字段

- `document` 保存证件类型 `type`、版式 `layout_version`、名称 `name`、主号码 `number`、签发国 `issuing_country`、签发机构 `issuing_authority`、交付日期 `issued_date`、证件有效期止 `expiry_date`。
- `persons[]` 每人一条，含角色、姓名（原文、姓、名、读音、拉丁字母、旧姓、通称）、出生日期、性别、国籍或地区、住址、本籍、个人编号 `my_number`。持卡人用 `role=holder`。多人证明按人绑定号码和关系，不按页面共用。
- `extensions` 保存证件专属字段。变更记录保留日期、变更项、值和来源页，按可确定的时间顺序解析现值。无法判定时保留原文并标记复核。
- 详细模式保留字段的 `value`、`status`、`source`、页码和面别。普通字段可保留 `raw`。号码用字符串保留前导零，日期保留和历原文并转为 YYYY-MM-DD。未提交对应面用 `not_provided`，版式无此项用 `not_present`，无法辨认用 `unreadable`。不得按姓名推测读音或国籍。

## 主号码映射

| 类型 | document.number | persons[i].my_number |
|---|---|---|
| `my_number_card` | 持卡人的个人编号，同值或同时为空 | 背面个人番号 |
| `residence_card` | 在留カード番号 | 无 |
| `specified_residence_card` | 在留カード番号 | 背面个人番号，独立抽取 |
| `special_permanent_resident_certificate` | 特別永住者証明書番号 | 普通版无 |
| `drivers_license` | 免許証番号 | 无 |
| `driving_record_certificate` | 運転経歴証明書番号 | 无 |
| `health_insurance_eligibility_certificate` | 被保険者番号或「番号」栏，保留记号与枝番为独立字段 | 无 |
| `student_id` | 学籍番号或学生番号 | 无 |
| `passport` | 旅券番号 | 无 |
| `residence_certificate` | 仅明确标注的证明书编号，否则为空 | 按人选载 |
| `family_register` | 仅明确标注的证明书编号，否则为空 | 无 |
| `other_official_document` / `unknown` | 前者只收明确的文书编号，后者为空 | 不自动提取 |

这里的主号码是 API 映射约定，不保证跨机构唯一。禁止用任意一串 12 位数字判断证件类型。

## 个人编号卡的处理顺序

1. 仅在业务允许处理个人编号时启用。确认类型和面别，正反面同时提交时核对姓名、出生日期。若疑似混卡，停止合并并要求复核。
2. 在本地用二维码解码器读取背面个人编号 QR。仅接受已支持格式的载荷，按 12 位数字和检验位验证。不要从任意 URL 或其他二维码中搜索数字。具体载荷格式仍需用授权样本验证。
3. 对背面「個人番号」印刷栏独立 OCR，校验后交叉比对。二维码优先是工程策略，校验通过不能证明证件真伪或持有人身份。
4. Go 只解析一次个人编号。生成响应时，只有 `my_number_card` 将持卡人 `my_number` 投影到 `document.number`。两处共享值、状态、来源和脱敏策略。禁止在日志、错误信息、原始 OCR 旁路或 QR 原文中泄露号码。

| 输入 | 两字段返回值 | 处理 |
|---|---|---|
| QR 校验通过，印刷值一致或不可读 | QR 值 | 来源 `back_qr` |
| QR 缺失或无效，印刷值通过校验 | OCR 值 | 来源 `back_ocr`，标记复核 |
| QR 与可读的印刷号码冲突 | 同为 null | `conflict`，优先呈交 QR 候选供受控复核 |
| 只传正面、两者均不可用、未启用提取 | 同为 null | 分别标为 `not_provided`、`unreadable` 或 `invalid`、`redacted` |

依据见[个人信息保护委员会的 QR 说明](https://www.ppc.go.jp/news/careful_information/qrcode/)和[e-Gov 个人编号检验位规则](https://laws.e-gov.go.jp/law/426M60000008085/20260526_508M60004008006)。特定在留卡背面另按其版式处理，不预设 QR 载荷与个人编号卡相同。

## 各证件的可见字段

### 個人番号カード

正面有姓名、住址、出生日期、性别、卡片有效期、签发市区町村、追记栏、电子证书有效期填写栏。后者保存为 `electronic_certificate_expiry`，不得覆盖卡片期限。背面有个人编号、姓名、出生日期、二维码。正面四位数字和卡片制造编号均不作主号码。参见[数字厅卡面图](https://www.digital.go.jp/assets/contents/node/basic_page/field_ref_resources/75540031-2bab-41ee-9671-0772f5cd82a6/8406f32e/20251203_policies_mynumber_local-government_outline_01.pdf#page=4)及[厚生劳动省的期限说明](https://www.mhlw.go.jp/content/10200000/001516101.pdf#page=11)。

### 在留カード、特定在留カード、特別永住者証明書

- 普通在留卡正面有卡号、姓名、出生日期、性别、国籍或地区、住居地、在留资格、就劳限制、在留期限届满日、卡片有效期。分别保存 `residence_status`、`work_restriction`、`period_of_stay_expiry` 和 `document.expiry_date`。背面读取住居地变更记录、资格外活动许可、在留申请中等追记。
- 2026-06-13 及以前签发的旧版另有在留期间、许可种类、许可日期和交付日期。自 2026-06-14 起新版仅在 IC 中记录这四项，图片抽取不得补算。新版仍有在留期限届满日。
- 特定在留卡单列类型。采用新版在留字段，正面追记栏可有通称，背面另有个人编号。仅凭新版日期不能断定为特定卡，证据不足时标记类型待复核。
- 普通特别永住者证明书读取证明书编号、姓名、出生日期、性别、国籍或地区、住居地、证件有效期及背面住居地变更记录。不要套用在留卡的工作限制字段。

参见出入国在留管理厅的[新旧卡面比较](https://www.moj.go.jp/isa/content/001472761.pdf#page=1)、[特定在留卡问答 Q3-1、Q3-2](https://www.moj.go.jp/isa/tokutei)和[特别永住者证明书样式](https://www.moj.go.jp/isa/applications/faq/newimmiact_2_index.html)。

### 運転免許証、運転経歴証明書

- 驾驶证有姓名、出生日期、地址、交付日、有效期、证号、公安委员会、条件、优良标志、准驾类别和「二・小・原」「他」「二種」三个日期栏。背面读取备注和变更。交付日旁的管理数字不拼入证号。见[e-Gov 驾驶证样式](https://laws.e-gov.go.jp/data/MinisterialOrdinance/335M50000002060/620362_2/pict/2FH00000021949.pdf#page=1)。
- 驾驶经历证明书有姓名、出生日期、地址、交付日、证号、公安委员会、原驾照类别、背面备注。类别表示历史资格，不推断当前驾驶权限或有效期。见[警察厅样式](https://www.npa.go.jp/laws/notification/koutuu/menkyo/menkyo20241101_24.pdf#page=410)。

### 資格確認書

按国保、职工健康保险、后期高龄者医疗等版式区分。候选项包括保险制度、姓名、出生日期、性别、地址、本人或家属、被保险人或户主姓名、记号、番号、枝番、保险者编号及名称、交付者、交付日、资格取得日、生效日、适用开始日、有效期、自付比例及适用日期。保险者编号标识机构，不作个人号码。见厚生劳动省[各制度样式](https://www.mhlw.go.jp/content/10200000/001516101.pdf#page=6)和[国保样式](https://www.mhlw.go.jp/content/12401000/001245120.pdf#page=169)。

### 学生証、旅券

- 学生证按学校适配，候选项有学校、学籍号、姓名、出生日期、学部、学科、班级、交付日、有效期。背面贴纸可能含地址、校区和通学区间。见[学习院大学样张](https://www.univ.gakushuin.ac.jp/life/docs/Campus_Life_2024_web.pdf#page=35)和[明治大学说明](https://www.isc.meiji.ac.jp/~kokunichi/2025_binran.pdf#page=51)。
- 日本护照资料页有种类、签发国代码、护照号、姓、名、国籍、出生日期、性别、本籍、签发日、有效期、签发机构、签名栏和两行机读区。保留 MRZ 校验结果，本籍不能当作出生地或现住址。见[JASSO 样张](https://www.jasso.go.jp/ryugaku/scholarship_a/gakubu/__icsFiles/afieldfile/2021/08/28/2022g_sample.pdf#page=13)和[外务省新版说明](https://www.mofa.go.jp/mofaj/toko/passport/pagew_000001_01222.html)。外国护照字段需按签发国另验。

### 住民票の写し、戸籍謄本・抄本及其他证明

- 住民票逐人记录姓名、出生日期、性别、地址、前地址、成为居民日期、定居日期。选载户主及关系、本籍、笔头者、个人编号、住民票代码。外国居民另可有国籍或地区、通称、居民类别、在留资格、在留期间及届满日、在留卡等号码。住民票代码单独处理。见[刈谷市](https://www.city.kariya.lg.jp/faq/q_kurashi/q_todokede/1002042/1018366.html)和[静冈市](https://www.city.shizuoka.lg.jp/s8436/s013609.html)。
- 户籍区分全部或个人事项。文书层保存本籍、笔头者、户籍事项。逐人保存姓名、读音、出生日期、父母、亲属关系及身份事项事件列表，如出生、婚姻、死亡。笔头者与住民票户主分开。见[广岛市](https://www.city.hiroshima.lg.jp/faq/koseki/1001556/1001805.html)、[北区样张入口](https://www.city.kita.lg.jp/living/registration/1001590/1001530/1001536/1001537.html)和[神户市读音说明](https://www.city.kobe.lg.jp/a53715/koseki_furigana.html)。
- 其他政府证明只映射可明确识别的通用字段，保留有标签的扩展项和来源页。无可靠分类时返回 `unknown`，不自动映射敏感号码。
