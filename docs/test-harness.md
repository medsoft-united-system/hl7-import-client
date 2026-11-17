# Одноразовый fake HIS для T2/T4/T5

`internal/testsupport/fakehis` используется из Go-тестов и создаёт свои localhost endpoints. Рабочие Docker, HIS/LIS, пользовательские API keys и сертификаты не нужны.

```sh
make test-network
make check
```

Нужны разрешения ОС на локальные TCP-сокеты. В песочнице Codex для них может требоваться escalation. Все listeners, HTTP-клиенты и активные соединения закрываются через `testing.TB.Cleanup`; для сценария NoACK cleanup также освобождает ожидание ответа. Константных портов нет, поэтому параллельный стенд не конфликтует с лабораторной 3.

## Использование в новом тесте

```go
server := fakehis.Start(t, fakehis.Config{Scenario: fakehis.Accept})
https := server.HTTPSClient()
apiURL := server.HTTPSURL()
mllpAddress := server.MLLPAddress()
tlsConfig := server.ClientTLSConfig()
```

`server.APIKey()` возвращает Credential для формирования явного JSON DTO token-запроса. Значение получается через Value(), но не печатается. `CAPEM()` возвращает только копию публичного CA для тестов настройки профиля. Ключи и CA signing key не пишутся на диск и не меняют системное доверие.

HTTPSClient проверяет созданный CA, не содержит клиентского сертификата и не следует redirects. В MLLP ClientTLSConfig проверяет серверный CA/hostname и предъявляет client certificate. Сервер требует и проверяет клиентскую цепочку/срок/Client Authentication EKU. Для этой тестовой среды выбран TLS 1.3; это не отдельное объявление минимальной версии всего C4. Локальный I/O deadline по умолчанию 2 секунды ускоряет тесты; производственные значения 10/30/30 из профиля относятся к будущим адаптерам.

## Сценарии

| Config.Scenario | Ответ/поведение |
|---|---|
| Accept | ADT → AA с фиксированным синтетическим UUID |
| Duplicate | AE / DUPLICATE без изменения счётчика пациентов |
| Validation | AE / VALIDATION |
| InternalError | AE / INTERNAL |
| RejectAccess | AR / AUTH и ERR-3 207 |
| WrongCorrelation | AA с намеренно неправильным MSA-2 |
| InvalidResult | AA с намеренно невалидным UUID |
| NoACK | Для ADT увеличивается счётчик simulated commit, ACK не отправляется |

Для допустимого NMD/N02 возвращается CONNECTED без изменения счётчика пациентов. Probe использует UAC и тот же mTLS. Config.FragmentReply пишет ACK по одному байту; тестовый клиент аналогично фрагментирует запрос, проверяя чтение TCP как потока. Неполные/слишком большие/не UTF-8/BOM/NUL/LF кадры закрываются без выдуманного ACK.

NoACK позволяет дождаться `server.Committed()`, затем проверить read deadline/отмену клиента. Канал сообщает только о достижении точки имитации commit, не о транзакции реальной БД. Клиент должен иметь свой deadline/cancellation. В snapshot доступны безопасные счётчики, control ID и SHA-256 фактически предъявленного client cert; raw UAC и сессия отсутствуют.

## Что проверено

- HTTPS token, refresh rotation и отказ старой пары; testConnection возвращает фактическую роль.
- Независимость mTLS и access: другой доверенный CN разрешён; роль LIS, устаревший access или принудительный отказ дают AR.
- Отсутствующий, недоверенный, просроченный и wrong-EKU client cert; чужой CA сервера, неверный hostname и несовместимая версия TLS не допускаются до обработчика сообщения.
- AA/AE/AR, correlation, собственный ACK MSH-10, сохранение trigger event при protocol refusal и ERR auth-ошибки. Реальный C4 decoder пока отсутствует: тесты проверяют ожидаемые поля/bytes напрямую.
- Предельный размер payload 1 MiB, неполный реальный TLS-кадр, фрагментация, timeout после simulated commit и отсутствие credentials в обычной диагностике.

## Ограничения

В стенде одна текущая синтетическая сессия на экземпляр; новый token/refresh заменяет её. Access — явно фиктивная непрозрачная строка, не настоящий подписанный JWT. TLS реальный, проверка JWT и клинические транзакции не реализованы. Сервер проверяет ограниченный envelope MSH/UAC/EVN/PID/PV1/DG1 либо MSH/UAC/NCK; он не выполняет полноценную HL7-валидацию, XML mapping или сохранение пациента/диагнозов.

Исход выбирается Config.Scenario, а не специальным patient/control ID. Для AA используется фиксированный UUID, для Duplicate — заранее заданный отказ; модель полной БД не эмулируется. Эти значения нельзя использовать как данные настоящего импорта. Байты общего пакета C4 пока не перенесены и conformance с ним не заявляется.

Пакет нельзя импортировать из runtime-кода приложения; архитектурная проверка охватывает internal и cmd. Текущий GUI продолжает использовать явный in-memory fake, а производственные HTTPS/MLLP/HL7 адаптеры относятся к последующим этапам.
