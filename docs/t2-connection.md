# T2: профиль и подключение

## Хранение

Профиль содержит название, HTTPS origin, MLLP host/port, отдельные CA HTTPS/MLLP, пути client cert/private key и SourceTimeZone. Для macOS key должен иметь права 0600/0400; проверяются формат, соответствие пары, срок и Client Authentication EKU. Ключевой файл читается ограниченно и не копируется в настройки.

Профиль сохраняется атомарной заменой JSON-файла с mode 0600 в приватной директории. В JSON нет API key, access или refresh. CredentialRef — только непрозрачная ссылка на запись приложения в Keychain. В записи Keychain находятся API key и digest привязки к профилю/публичным TLS-материалам. Access/refresh предназначены только для памяти процесса.

Используется `github.com/keybase/go-keychain v0.0.1`: нативный Security.framework, без shell/security CLI и передачи секрета в process arguments. Service: `org.medsoft.hl7-import-client.apikey`, отдельный account на credential reference, запрет синхронизации и доступ только при разблокированном устройстве. Query/Delete ограничены этим service и точным reference. На других ОС нет fallback в plaintext.

## Проверки

```sh
go test -race ./internal/domain ./internal/adapters/settings
# Явная проверка одной новой синтетической записи в пользовательском Keychain:
HL7_TEST_NATIVE_KEYCHAIN=1 go test -run TestNativeKeychainRoundTrip -timeout=30s ./internal/adapters/settings
```

Обычные unit-тесты используют подставной backend. Нативный opt-in тест не читает старые записи; после проверки удаляет только созданную им запись. Реальная проверка на машине разработки прошла 19.11.2026. Для неразблокированного/недоступного Keychain операция возвращает понятную ошибку, файл с секретом не создаётся.

## Сетевые адаптеры

HTTPS-клиент сохраняет C4 JSON endpoints и отдельную проверку роли HL7Import. TLS проверяет выбранный CA и hostname, не предъявляет client cert и не следует redirects. POST не повторяется автоматически. Responses ограничены 64 КиБ; дублирующиеся JSON keys, алиасы известных полей, неправильные типы и сроки токенов отвергаются. Неизвестные дополнительные capabilities testConnection допустимы. Ошибки не содержат тела ответа, credential или необработанного transport error.

Отдельный mTLS NMD/N02 probe проверяет клиентскую пару, серверную цепочку/hostname, framing и ACK correlation/CONNECTED. Probe не создаёт пациента. Это минимальный production probe для T2; кодирование ADT пациента и полный MLLP Exchange остаются T4/T5. Для обоих каналов выбран TLS 1.3.

Настройки/сервис/UI подключаются следующими коммитами этой ветки. До их завершения обычное окно остаётся демонстрацией T1.
