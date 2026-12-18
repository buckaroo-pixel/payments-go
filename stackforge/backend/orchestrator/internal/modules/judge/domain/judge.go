// Package domain — типы запроса/результата проверки кода и правила вердикта.
// Форма запроса и результата — исторически поля Judge0 1.13.1 (id статусов,
// time в секундах строкой, memory в КБ): это REST-контракт orchestrator для
// core-api, и он не зависит от того, какой движок проверки стоит за ним
// (сейчас go-judge, см. application/port.Judge).
package domain

import (
	"strings"
	"unicode/utf8"
)

// SubmitRequest — запрос на проверку кода.
type SubmitRequest struct {
	SourceCode string `json:"source_code"`
	LanguageID int    `json:"language_id"`
	Stdin      string `json:"stdin,omitempty"`
	// ExpectedOutput — если задан, вывод программы сравнивается с ним
	// (OutputMatches) и выставляется status.id=4 (Wrong Answer) при
	// несовпадении; пустой — сравнения нет, успешный запуск = 3 (Accepted),
	// как у Judge0 без expected_output.
	ExpectedOutput string `json:"expected_output,omitempty"`
	// CPUTimeLimit — лимит процессорного времени в секундах (имя поля — как
	// в Judge0, cpu_time_limit); nil — лимит движка по умолчанию.
	CPUTimeLimit *float64 `json:"cpu_time_limit,omitempty"`
}

type Status struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
}

// Result — результат проверки кода.
type Result struct {
	Stdout        *string `json:"stdout"`
	Stderr        *string `json:"stderr"`
	CompileOutput *string `json:"compile_output"`
	Message       *string `json:"message"`
	Status        Status  `json:"status"`
	Time          *string `json:"time"`
	Memory        *int    `json:"memory"`
}

// Статусы проверки — id и названия Judge0 1.13.1 (app/enumerations/
// status.rb). core-api сравнивает только id (3 — зачтено), названия
// показываются студенту в разборе упавшего теста.
var (
	StatusAccepted      = Status{ID: 3, Description: "Accepted"}
	StatusWrongAnswer   = Status{ID: 4, Description: "Wrong Answer"}
	StatusTimeLimit     = Status{ID: 5, Description: "Time Limit Exceeded"}
	StatusCompileError  = Status{ID: 6, Description: "Compilation Error"}
	StatusSIGSEGV       = Status{ID: 7, Description: "Runtime Error (SIGSEGV)"}
	StatusSIGXFSZ       = Status{ID: 8, Description: "Runtime Error (SIGXFSZ)"}
	StatusSIGFPE        = Status{ID: 9, Description: "Runtime Error (SIGFPE)"}
	StatusSIGABRT       = Status{ID: 10, Description: "Runtime Error (SIGABRT)"}
	StatusNZEC          = Status{ID: 11, Description: "Runtime Error (NZEC)"}
	StatusRuntimeOther  = Status{ID: 12, Description: "Runtime Error (Other)"}
	StatusInternalError = Status{ID: 13, Description: "Internal Error"}
)

// StatusBySignal — статус программы, убитой сигналом: то же соответствие,
// что Status.find_runtime_error_by_status_code в Judge0 1.13.1.
func StatusBySignal(signal int) Status {
	switch signal {
	case 11:
		return StatusSIGSEGV
	case 25:
		return StatusSIGXFSZ
	case 8:
		return StatusSIGFPE
	case 6:
		return StatusSIGABRT
	default:
		return StatusRuntimeOther
	}
}

// OutputMatches — совпадает ли вывод программы с ожидаемым. Повторяет
// сравнение Judge0 1.13.1 один в один, чтобы существующие тест-кейсы
// сохранили вердикты (app/jobs/isolate_job.rb, determine_status и strip):
//
//	elsif submission.expected_output.nil? || strip(submission.expected_output) == strip(submission.stdout)
//	  return Status.ac
//	...
//	def strip(text)
//	  return nil unless text
//	  text.split("\n").collect(&:rstrip).join("\n").rstrip
//	rescue ArgumentError
//	  return text
//	end
//
// То есть: хвостовые пробельные символы каждой строки и пустые строки в
// конце не важны, ведущие пробелы и пустые строки в середине — важны.
// Пустой stdout Judge0 хранит как nil (verify: program_stdout = nil if
// empty), а strip(nil) = nil, поэтому пустой вывод не совпадает ни с каким
// ожидаемым — даже со строкой из одних пробелов. Отсутствие ожидаемого
// вывода (expected_output nil) вызывающий обрабатывает сам: сравнения нет.
func OutputMatches(expected, stdout string) bool {
	if stdout == "" {
		return false
	}
	return judge0Strip(expected) == judge0Strip(stdout)
}

// judge0Strip — String#split("\n") + rstrip каждой строки + join + rstrip.
// rstrip в Ruby срезает только ASCII-пробельные символы и NUL; на
// невалидном UTF-8 split бросает ArgumentError, и Judge0 сравнивает текст
// как есть.
func judge0Strip(s string) string {
	if !utf8.ValidString(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, rubySpace)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), rubySpace)
}

// rubySpace — пробельные символы String#rstrip в Ruby: NUL, \t, \n, \v,
// \f, \r и пробел.
const rubySpace = "\x00\t\n\v\f\r "
