package gojudge

import (
	"strings"
	"time"
)

// Таблица языков: id — те же, что у Judge0 1.13.1 (они лежат в базе у
// задач и сабмитов и в белом списке submissionsdomain.Languages core-api),
// команды — под образ infra/go-judge (Debian 13): пути и версии задаёт
// Dockerfile, меняются вместе с ним.
//
// Имена исходников и точки входа — как у Judge0 (Main.java с классом Main,
// Main.kt → класс MainKt, Main.cs с любым static Main), чтобы решения,
// написанные под Judge0, собирались без правок. Сборка — один раз на
// исходник (см. artifactCache): результат упаковывается в один файл
// (бинарник, jar или exe), который сохраняется в кэше go-judge.

// Лимиты по умолчанию. Judge0 у нас стоял с настройками judge0.conf по
// умолчанию (app/helpers/config.rb): CPU 5 с, память 128000 КБ, стек
// 64000 КБ, 60 процессов, вывод 1024 КБ. Память поднята до 256 МиБ:
// go-judge на cgroup v2 считает пик через memory.peak (ядро ≥ 5.19), куда
// попадает и страничный кэш, так что прежние 125 МиБ резали бы то, что
// Judge0 пропускал. Вердикт «зачтено» от этого не может смениться на
// «не зачтено» — лимит только шире.
const (
	defaultCPULimit  = 5 * time.Second
	maxCPULimit      = 15 * time.Second // MAX_CPU_TIME_LIMIT Judge0
	clockFactor      = 3                // астрономическое время = 3 × CPU
	defaultMemory    = 256 << 20
	defaultStack     = 64000 << 10
	defaultProcs     = 64
	outputMax        = 1024 << 10 // stdout и stderr — как MAX_FILE_SIZE Judge0
	compileOutputMax = 64 << 10

	compileCPULimit   = 20 * time.Second
	compileClockLimit = 25 * time.Second // core-api ждёт ответа 30 с
	compileMemory     = 1 << 30
	compileProcs      = 256
)

// language — как собрать и запустить решение на одном языке.
type language struct {
	// source — имя файла исходника в рабочем каталоге.
	source string
	// compile — команда сборки для bash -c; пустая — язык интерпретируемый,
	// исходник запускается как есть.
	compile string
	// compileEnv — окружение сборки сверх baseEnv.
	compileEnv []string
	// compileMemory — лимит памяти сборки; 0 — compileMemory.
	compileMemory uint64
	// artifact — единственный файл, который оставляет сборка и который
	// уходит в кэш go-judge.
	artifact string
	// run — команда запуска (без оболочки).
	run []string
	// memory и procs — лимиты запуска; 0 — значения по умолчанию.
	memory uint64
	procs  uint64
}

func (l language) compiled() bool { return l.compile != "" }

// baseEnv — окружение и сборки, и запуска. C.UTF-8 обязательна: без неё
// Java и Mono выводят кириллицу вопросами.
var baseEnv = []string{
	"PATH=/usr/local/bin:/usr/bin:/bin",
	"HOME=/tmp",
	"LANG=C.UTF-8",
	"LC_ALL=C.UTF-8",
}

// jvmFlags — флаги JVM запуска решения. В песочнице go-judge нет /sys, и
// JVM не видит лимиты cgroup: без явных -Xmx и числа процессоров она
// подбирает кучу и потоки по всему серверу. SerialGC и один процессор —
// меньше потоков и процессорного времени на старт.
var jvmFlags = []string{
	"-XX:+UseSerialGC",
	"-XX:ActiveProcessorCount=1",
	"-Xmx384m",
	"-Xss64m",
	"-Dfile.encoding=UTF-8",
	"-Dstdout.encoding=UTF-8",
	"-Dstderr.encoding=UTF-8",
}

// jvmCompileFlags — флаги JVM самих javac/jar/kotlinc (через -J или
// JAVA_OPTS): C1 без C2 быстрее на коротком запуске компилятора.
var jvmCompileFlags = []string{"-XX:+UseSerialGC", "-XX:TieredStopAtLevel=1"}

const kotlinStdlib = "/usr/local/lib/kotlinc/lib/kotlin-stdlib.jar"

var languages = map[int]language{
	// Python 3 (Judge0: 3.8.1) — 3.13.
	71: {
		source: "script.py",
		run:    []string{"/usr/bin/python3", "script.py"},
	},
	// JavaScript (Node.js; Judge0: 12.14.0) — Node.js 20.
	63: {
		source: "script.js",
		run:    []string{"/usr/bin/node", "script.js"},
	},
	// Go (Judge0: 1.13.5) — 1.24. Прогретый кэш стандартной библиотеки
	// копируется из образа (см. infra/go-judge/Dockerfile): окружение и
	// флаги обязаны совпадать с прогревом, иначе кэш не сработает.
	60: {
		source:     "main.go",
		compile:    "cp -r /usr/local/lib/gocache-warm /tmp/gocache && go build -ldflags='-s -w' -o main main.go",
		compileEnv: []string{"GOCACHE=/tmp/gocache", "GOPATH=/tmp/gopath", "GOTOOLCHAIN=local", "CGO_ENABLED=0"},
		artifact:   "main",
		run:        []string{"./main"},
	},
	// Java (Judge0: OpenJDK 13) — OpenJDK 21, публичный класс Main.
	// Классов после javac может быть несколько (вложенные), поэтому
	// артефакт — jar.
	62: {
		source: "Main.java",
		compile: "javac " + withJ(jvmCompileFlags) + " -encoding UTF-8 -d classes Main.java" +
			" && jar " + withJ(jvmCompileFlags) + " cf main.jar -C classes .",
		artifact: "main.jar",
		run:      append(append([]string{"/usr/bin/java"}, jvmFlags...), "-cp", "main.jar", "Main"),
		memory:   512 << 20,
		procs:    128,
	},
	// C++ (Judge0: GCC 9.2.0) — GCC 14, -O2. Флаги совпадают с
	// предкомпилированным bits/stdc++.h из образа — иначе GCC его не берёт.
	54: {
		source:   "main.cpp",
		compile:  "g++ -O2 -pipe -o main main.cpp -lm",
		artifact: "main",
		run:      []string{"./main"},
	},
	// C (Judge0: GCC 9.2.0) — GCC 14, -O2. -fpermissive возвращает
	// поведение GCC 9: неявные объявления функций и int — предупреждения,
	// а не ошибки, как с GCC 14.
	50: {
		source:   "main.c",
		compile:  "gcc -O2 -pipe -fpermissive -o main main.c -lm",
		artifact: "main",
		run:      []string{"./main"},
	},
	// C# (Judge0: Mono 6.6) — Mono 6.12.
	51: {
		source:   "Main.cs",
		compile:  "mcs -optimize+ -r:System.Numerics.dll -out:main.exe Main.cs",
		artifact: "main.exe",
		run:      []string{"/usr/bin/mono", "main.exe"},
		memory:   512 << 20,
		procs:    128,
	},
	// Kotlin (Judge0: 1.3.70) — 2.4.20 на OpenJDK 21. Функция main верхнего
	// уровня в Main.kt → класс MainKt, как в Judge0; стандартная
	// библиотека — из образа, в jar решения не вкладывается.
	78: {
		source:        "Main.kt",
		compile:       "JAVA_OPTS='" + strings.Join(jvmCompileFlags, " ") + " -Xmx1g -Xss4m' /usr/local/lib/kotlinc/bin/kotlinc Main.kt -d main.jar",
		compileMemory: 1536 << 20,
		artifact:      "main.jar",
		run:           append(append([]string{"/usr/bin/java"}, jvmFlags...), "-cp", kotlinStdlib+":main.jar", "MainKt"),
		memory:        512 << 20,
		procs:         128,
	},
	// PHP (Judge0: 7.4.1) — 8.4.
	68: {
		source: "script.php",
		run:    []string{"/usr/bin/php", "script.php"},
	},
}

// withJ превращает флаги JVM в аргументы javac/jar: каждый — через -J.
func withJ(flags []string) string {
	return "-J" + strings.Join(flags, " -J")
}
