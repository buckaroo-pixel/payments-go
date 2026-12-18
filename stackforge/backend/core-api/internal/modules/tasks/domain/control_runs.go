package domain

// ControlRunKind — вид контрольного прогона чекера (см. Волна 2, Блок 4).
type ControlRunKind string

const (
	ControlRunReference ControlRunKind = "reference"
	ControlRunEmpty     ControlRunKind = "empty"
	ControlRunBypass    ControlRunKind = "bypass"
)

// ControlRunKinds — порядок показа и проверки.
var ControlRunKinds = []ControlRunKind{ControlRunReference, ControlRunEmpty, ControlRunBypass}

// ControlRunState — состояние одного вида прогона по данным сервера.
type ControlRunState string

const (
	// ControlRunNone — подходящего завершённого прогона ещё нет.
	ControlRunNone ControlRunState = "none"
	// ControlRunMatched — исход совпал с ожиданием.
	ControlRunMatched ControlRunState = "matched"
	// ControlRunMismatched — исход противоположен ожиданию.
	ControlRunMismatched ControlRunState = "mismatched"
)

// ExpectPassed — эталон должен пройти, пустая и обходная попытки — упасть.
func (k ControlRunKind) ExpectPassed() bool { return k == ControlRunReference }

// EvaluateControlRun — сопоставляет последний завершённый прогон с
// ожиданием. Единственное место этого правила: и счётчик в конструкторе,
// и Verify читают его отсюда, второго источника истины нет.
func EvaluateControlRun(kind ControlRunKind, found, passed bool) ControlRunState {
	if !found {
		return ControlRunNone
	}
	if passed == kind.ExpectPassed() {
		return ControlRunMatched
	}
	return ControlRunMismatched
}
