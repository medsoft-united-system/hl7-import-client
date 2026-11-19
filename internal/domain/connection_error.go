package domain

type ConnectionErrorCode uint8

const (
	InvalidProfile ConnectionErrorCode = iota + 1
	InvalidCertificate
	PrivateKeyPermissions
	StorageUnavailable
	CredentialMissing
	ProfileBindingMismatch
	Unauthorized
	Forbidden
	TLSFailure
	NetworkFailure
	RequestTimeout
	InvalidProtocol
	WrongRole
	NotConnected
	OperationCanceled
)

// Field is a fixed field label, never an input value or remote diagnostics.
type ConnectionError struct {
	Code  ConnectionErrorCode
	Field string
}

func (e ConnectionError) Error() string {
	message := connectionMessage(e.Code)
	if e.Field != "" {
		message += " Поле: " + e.Field + "."
	}
	return message
}
func connectionMessage(code ConnectionErrorCode) string {
	switch code {
	case InvalidProfile:
		return "Проверьте настройки профиля."
	case InvalidCertificate:
		return "Не удалось прочитать или проверить CA, сертификат и соответствующий private key."
	case PrivateKeyPermissions:
		return "Private key должен быть доступен только владельцу (права 0600 или 0400)."
	case StorageUnavailable:
		return "Не удалось сохранить или прочитать настройки/Keychain."
	case CredentialMissing:
		return "Введите API key для этого профиля."
	case ProfileBindingMismatch:
		return "Профиль или сертификаты изменились. Сохраните профиль с его API key заново."
	case Unauthorized:
		return "HIS отклонила ключ или сервисную сессию. Подключитесь заново."
	case Forbidden:
		return "HIS запретила доступ. Проверьте права сервисного аккаунта."
	case TLSFailure:
		return "TLS-проверка не пройдена. Проверьте CA, hostname и сертификаты."
	case NetworkFailure:
		return "Сервер недоступен. Проверьте адрес и запущена ли HIS."
	case RequestTimeout:
		return "Истекло время ожидания ответа сервера."
	case InvalidProtocol:
		return "Сервер вернул некорректный или несовместимый ответ."
	case WrongRole:
		return "Для импорта требуется сервисная роль HL7Import."
	case NotConnected:
		return "Сначала сохраните профиль и проверьте подключение."
	case OperationCanceled:
		return "Операция отменена."
	default:
		return "Не удалось выполнить операцию подключения."
	}
}
