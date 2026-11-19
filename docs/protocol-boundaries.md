# Протокольные границы T1

Источник профиля — C4-v1, merge-коммит HIS `428704daab5d0aea25b80a8b707146b108f380ac` ([PR №32](https://github.com/medsoft-united-system/hospital-information-system/pull/32)). Общие fixtures пока не перенесены по договорённости. Типы ниже подготавливают независимую реализацию T2/T4/T5 и сами сетевых запросов не выполняют.

## Авторизация

`ports.AuthClient` привязан конструктором будущего адаптера к одному HTTPS-профилю. `Token` принимает API key, `Refresh` — refresh credential, `TestConnection` — access credential. Смена профиля требует нового клиента и сессии. Никакого глобального токена или автоматического fallback на API key в интерфейсе нет.

`domain.Session` содержит access/refresh и оба срока истечения. Это внутренний тип, а не JSON DTO endpoint. В T2 адаптер преобразует существующие поля `accessToken`, `accessTokenExpiresAt`, `refreshToken`, `refreshTokenExpiresAt` явно, сохраняя wire-формат HIS. Для HL7-импорта ответ testConnection должен содержать фактическую роль `HL7Import`.

`domain.Credential` скрывает значение в обычном fmt и JSON. `Value()` — явное получение строки для отправки; это не шифрование памяти и не замена keychain. Нельзя преобразовывать credential в обычную строку заранее для хранения или диагностики. JSON-сериализация credential намеренно даёт `[скрыто]`, поэтому сетевой адаптер должен создавать отдельный DTO.

## HL7

`ports.HL7Codec` кодирует пациента или NMD probe и декодирует ACK относительно исходного сообщения. Он не работает с сокетом. `Message` содержит control ID, вид сообщения и непрозрачный `Payload`. Payload копирует входные байты, скрывает их в fmt/JSON и возвращает отдельную копию через `Bytes()` для явной сетевой отправки. Это важно, поскольку внутри может находиться UAC.

`Acknowledgement` представляет MSA-1/2/3. При реализации T4 decoder обязан проверить тип ACK, correlation и UUID для AA пациента; у probe ожидается CONNECTED. Текст после decoding допускается в UI только после ограничения/очистки по профилю.

Версия 2.8, ADT A28, NMD N02, роль и лимиты профиля закреплены в `internal/ports/protocol.go`. Производственного кодировщика и доказательства byte-conformance пока нет.

## MLLP

`ports.MLLPClient` также привязан к одному профилю. Одна операция Exchange возвращает ответ, состояние отправки и публичные metadata серверного сертификата. Транспорт не повторяет сообщения и не подменяет их HTTP-вызовами.

Состояния `TransmissionNotStarted`, `TransmissionStarted`, `TransmissionComplete` различают отсутствие отправки, её начало и полную передачу. Последние два при отсутствии достоверного ACK означают неизвестный исход, а не гарантированный отказ HIS. Классификация относится к байтам HL7-кадра, а не TLS handshake. Формирование `ImportResult` и проверка ACK будут реализованы в use case/адаптерах последующих этапов.

`CertificateInfo` содержит только Subject/Issuer/serial/fingerprint/SAN/сроки. Private key и CA signing key не являются полями этих контрактов.
