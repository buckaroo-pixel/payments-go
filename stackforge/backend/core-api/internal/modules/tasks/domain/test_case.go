package domain

import "gitlab.devais.tech/ais/stackforge/services/core-api/internal/platform/apperr"

// TestCase — дочерняя сущность Task (только для задач code_judge), имеет
// смысл только в контексте своей задачи. Hidden-кейсы студенту не отдаются
// целиком — ни вход, ни ожидаемый выход (см. adapters/in/http.DTO). Name —
// необязательное имя для витрины (список тестов, детектор "валит один и
// тот же тест N раз подряд" в submissions) — пустая строка, если не
// задано; фолбэк "тест N" по позиции — забота отображающего слоя, не домена.
type TestCase struct {
	id             int64
	taskID         int64
	name           string
	input          string
	expectedOutput string
	hidden         bool
}

func NewTestCase(taskID int64, name, input, expectedOutput string, hidden bool) (*TestCase, error) {
	if expectedOutput == "" {
		return nil, apperr.Invalid("expected_output обязателен")
	}
	return &TestCase{taskID: taskID, name: name, input: input, expectedOutput: expectedOutput, hidden: hidden}, nil
}

// HydrateTestCase реконструирует TestCase из уже персистентного состояния.
func HydrateTestCase(id, taskID int64, name, input, expectedOutput string, hidden bool) *TestCase {
	return &TestCase{id: id, taskID: taskID, name: name, input: input, expectedOutput: expectedOutput, hidden: hidden}
}

// MarkPersisted — заносит id, сгенерированный БД при INSERT. У TestCase нет
// своих created_at/updated_at (см. миграцию) — заносить, кроме id, нечего.
func (c *TestCase) MarkPersisted(id int64) {
	c.id = id
}

// Update меняет содержимое тест-кейса — тот же набор проверок, что и при
// создании.
func (c *TestCase) Update(name, input, expectedOutput string, hidden bool) error {
	if expectedOutput == "" {
		return apperr.Invalid("expected_output обязателен")
	}
	c.name = name
	c.input = input
	c.expectedOutput = expectedOutput
	c.hidden = hidden
	return nil
}

func (c *TestCase) ID() int64              { return c.id }
func (c *TestCase) TaskID() int64          { return c.taskID }
func (c *TestCase) Name() string           { return c.name }
func (c *TestCase) Input() string          { return c.input }
func (c *TestCase) ExpectedOutput() string { return c.expectedOutput }
func (c *TestCase) Hidden() bool           { return c.hidden }
