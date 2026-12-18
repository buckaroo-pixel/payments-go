package command

import assistantdomain "gitlab.devais.tech/ais/stackforge/services/core-api/internal/modules/assistant/domain"

// Stream — куда агент в ходе ответа сообщает о происходящем: текст (по кускам)
// и шаги работы с инструментами. Любое поле может быть nil — событие
// пропускается. Ошибка колбэка (клиент отключился) прерывает ход.
type Stream struct {
	// Delta — очередной кусок текста ответа.
	Delta func(string) error
	// StepStart — агент начал вызов инструмента: id вызова, имя и подпись
	// для интерфейса («Ищу задачи: рекурсия»).
	StepStart func(id, name, label string) error
	// StepDone — вызов завершён: итог, сводка и найденные карточки.
	StepDone func(assistantdomain.Step) error
}

func (s Stream) delta(text string) error {
	if s.Delta == nil {
		return nil
	}
	return s.Delta(text)
}

func (s Stream) stepStart(id, name, label string) error {
	if s.StepStart == nil {
		return nil
	}
	return s.StepStart(id, name, label)
}

func (s Stream) stepDone(step assistantdomain.Step) error {
	if s.StepDone == nil {
		return nil
	}
	return s.StepDone(step)
}
