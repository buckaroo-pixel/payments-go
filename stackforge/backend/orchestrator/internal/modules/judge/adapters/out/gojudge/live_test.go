package gojudge

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	judgedomain "gitlab.devais.tech/ais/stackforge/services/orchestrator/internal/modules/judge/domain"
)

// Живая проверка на настоящем go-judge из образа infra/go-judge (в CI его
// нет, тест пропускается): GOJUDGE_TEST=1, адрес — GOJUDGE_URL (по
// умолчанию http://127.0.0.1:5050). Поднять:
//
//	docker build -t stackforge-go-judge infra/go-judge
//	docker run -d --rm --name go-judge --privileged --cgroupns=host \
//	  --shm-size=512m -p 127.0.0.1:5050:5050 stackforge-go-judge
//
// На каждом языке: заготовка редактора из фронтенда собирается и
// работает, верное решение переворота строки с кириллицей зачтено,
// неверное — 4, бесконечный цикл — 5, у компилируемых — ошибка сборки 6.
// Время сборки и запуска печатается (go test -v).

func liveEngine(t *testing.T) *Engine {
	t.Helper()
	if os.Getenv("GOJUDGE_TEST") != "1" {
		t.Skip("живой тест go-judge: GOJUDGE_TEST=1")
	}
	url := os.Getenv("GOJUDGE_URL")
	if url == "" {
		url = "http://127.0.0.1:5050"
	}
	return New(url)
}

const (
	liveInput    = "Привет, мир!\n"
	liveReversed = "!рим ,тевирП"
)

type liveLanguage struct {
	name     string
	id       int
	reverse  string
	wrong    string
	loop     string
	broken   string // пусто — язык интерпретируемый
	tplInput string // вход для заготовки; пусто — liveInput
	tplOut   string // ожидаемый вывод заготовки; пусто — liveInput
}

var liveLanguages = []liveLanguage{
	{
		name: "Python 3", id: 71,
		reverse: "print(input()[::-1])\n",
		wrong:   "print(input())\n",
		loop:    "while True:\n    pass\n",
	},
	{
		name: "JavaScript", id: 63,
		reverse: "const s = require(\"fs\").readFileSync(0, \"utf8\").replace(/\\n$/, \"\");\nconsole.log([...s].reverse().join(\"\"));\n",
		wrong:   "process.stdout.write(require(\"fs\").readFileSync(0, \"utf8\"));\n",
		loop:    "for (;;) {}\n",
	},
	{
		name: "Go", id: 60,
		reverse: `package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	r := []rune(strings.TrimRight(line, "\n"))
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	fmt.Println(string(r))
}
`,
		wrong:    "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"мир\") }\n",
		loop:     "package main\n\nfunc main() {\n\tx := 0\n\tfor {\n\t\tx++\n\t}\n}\n",
		broken:   "package main\n\nfunc main() { x := }\n",
		tplInput: "42\n",
		tplOut:   "42",
	},
	{
		name: "Java", id: 62,
		reverse: `import java.util.*;

public class Main {
    public static void main(String[] args) {
        Scanner in = new Scanner(System.in);
        System.out.println(new StringBuilder(in.nextLine()).reverse());
    }
}
`,
		wrong:  "public class Main { public static void main(String[] a) { System.out.println(\"мир\"); } }\n",
		loop:   "public class Main { public static void main(String[] a) { long x = 0; while (true) { x++; } } }\n",
		broken: "public class Main { public static void main(String[] a) { int x = } }\n",
	},
	{
		name: "C++", id: 54,
		reverse: `#include <bits/stdc++.h>
using namespace std;

int main() {
    string s;
    getline(cin, s);
    vector<string> cps;
    for (size_t i = 0; i < s.size();) {
        size_t j = i + 1;
        while (j < s.size() && (static_cast<unsigned char>(s[j]) & 0xC0) == 0x80) j++;
        cps.push_back(s.substr(i, j - i));
        i = j;
    }
    reverse(cps.begin(), cps.end());
    for (auto &c : cps) cout << c;
    cout << "\n";
}
`,
		wrong:  "#include <cstdio>\nint main() { puts(\"мир\"); }\n",
		loop:   "int main() { volatile long x = 0; for (;;) x++; }\n",
		broken: "int main() { int x = }\n",
	},
	{
		name: "C", id: 50,
		reverse: `#include <stdio.h>
#include <string.h>

int main(void) {
    char s[4096];
    if (!fgets(s, sizeof s, stdin)) return 0;
    size_t n = strcspn(s, "\n");
    size_t end = n;
    while (end > 0) {
        size_t start = end - 1;
        while (start > 0 && ((unsigned char)s[start] & 0xC0) == 0x80) start--;
        fwrite(s + start, 1, end - start, stdout);
        end = start;
    }
    putchar('\n');
    return 0;
}
`,
		wrong:  "#include <stdio.h>\nint main(void) { puts(\"мир\"); return 0; }\n",
		loop:   "int main(void) { volatile long x = 0; for (;;) x++; }\n",
		broken: "int main(void) { int x = }\n",
	},
	{
		name: "C#", id: 51,
		reverse: `using System;
using System.Linq;

public class Program
{
    public static void Main()
    {
        string line = Console.ReadLine();
        Console.WriteLine(new string(line.Reverse().ToArray()));
    }
}
`,
		wrong:  "using System;\npublic class P { public static void Main() { Console.WriteLine(\"мир\"); } }\n",
		loop:   "public class P { public static void Main() { long x = 0; while (true) { x++; } } }\n",
		broken: "public class P { public static void Main() { int x = } }\n",
	},
	{
		name: "Kotlin", id: 78,
		reverse: "fun main() {\n    println(readLine()!!.reversed())\n}\n",
		wrong:   "fun main() {\n    println(\"мир\")\n}\n",
		loop:    "fun main() {\n    var x = 0L\n    while (true) { x++ }\n}\n",
		broken:  "fun main() {\n    val x =\n}\n",
	},
	{
		name: "PHP", id: 68,
		reverse: "<?php\n$s = rtrim(fgets(STDIN), \"\\n\");\necho implode('', array_reverse(mb_str_split($s))), \"\\n\";\n",
		wrong:   "<?php\necho \"мир\\n\";\n",
		loop:    "<?php\nwhile (true) {}\n",
	},
}

// frontendTemplates читает заготовки редактора прямо из фронтенда, чтобы
// проверять ровно то, что видит студент.
func frontendTemplates(t *testing.T) map[int]string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "..", "..", "..", "frontend", "src", "entities", "task", "model", "judge0-languages.ts")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("чтение заготовок фронтенда: %v", err)
	}
	src := string(raw)
	start := strings.Index(src, "const templates")
	if start < 0 {
		t.Fatal("в judge0-languages.ts нет const templates")
	}
	re := regexp.MustCompile("(?s)\\n  (\\d+): `(.*?)`,")
	out := make(map[int]string)
	for _, m := range re.FindAllStringSubmatch(src[start:], -1) {
		id, _ := strconv.Atoi(m[1])
		// В шаблонной строке TS «\\» — это один обратный слэш.
		out[id] = strings.ReplaceAll(m[2], `\\`, `\`)
	}
	return out
}

func TestLiveLanguages(t *testing.T) {
	e := liveEngine(t)
	templates := frontendTemplates(t)
	oneSecond := 1.0

	for _, l := range liveLanguages {
		t.Run(l.name, func(t *testing.T) {
			check := func(what, source, stdin, expected string, wantID int) time.Duration {
				t.Helper()
				start := time.Now()
				res, err := e.Submit(t.Context(), judgedomain.SubmitRequest{
					SourceCode: source, LanguageID: l.id, Stdin: stdin, ExpectedOutput: expected, CPUTimeLimit: &oneSecond,
				})
				took := time.Since(start)
				if err != nil {
					t.Fatalf("%s: %v", what, err)
				}
				if res.Status.ID != wantID {
					t.Errorf("%s: статус %d %s, ожидали %d; stdout=%q stderr=%q compile=%q message=%q",
						what, res.Status.ID, res.Status.Description, wantID,
						deref(res.Stdout), deref(res.Stderr), deref(res.CompileOutput), deref(res.Message))
				}
				t.Logf("%-26s %-22s за %6d мс (cpu %s с, память %v КБ)", what, res.Status.Description, took.Milliseconds(), deref(res.Time), memKB(res.Memory))
				return took
			}

			tpl, ok := templates[l.id]
			if !ok {
				t.Fatalf("нет заготовки фронтенда для языка %d", l.id)
			}
			in, out := liveInput, strings.TrimSuffix(liveInput, "\n")
			if l.tplInput != "" {
				in, out = l.tplInput, l.tplOut
			}
			check("заготовка", tpl, in, out, 3)

			check("переворот: сборка+запуск", l.reverse, liveInput, liveReversed, 3)
			check("переворот: из кэша", l.reverse, liveInput, liveReversed, 3)
			check("неверный ответ", l.wrong, liveInput, liveReversed, 4)
			check("бесконечный цикл", l.loop, "", "1", 5)
			if l.broken != "" {
				check("ошибка сборки", l.broken, "", "1", 6)
			}
		})
	}
}

// Ошибки выполнения и лимиты — на Python и C, как их видел Judge0.
func TestLiveRuntimeErrors(t *testing.T) {
	e := liveEngine(t)
	cases := []struct {
		name   string
		lang   int
		source string
		wantID int
	}{
		{"исключение — NZEC", 71, "raise SystemExit(3)\n", 11},
		{"память сверх лимита", 71, "a = bytearray(600 * 1024 * 1024)\nprint(len(a))\n", 12},
		{"сегфолт", 50, "int main(void) { volatile int *p = 0; return *p; }\n", 7},
		{"abort", 50, "#include <stdlib.h>\nint main(void) { abort(); }\n", 10},
		{"вывод сверх лимита", 71, "import sys\nsys.stdout.write('x' * (4 << 20))\n", 8},
		{"fork-бомба упирается в лимит процессов", 71, "import os, time\nn = 0\ntry:\n    for _ in range(1000):\n        if os.fork() == 0:\n            time.sleep(2)\n            os._exit(0)\n        n += 1\nexcept OSError:\n    raise SystemExit(7)\n", 11},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := e.Submit(t.Context(), judgedomain.SubmitRequest{SourceCode: c.source, LanguageID: c.lang, ExpectedOutput: "1"})
			if err != nil {
				t.Fatal(err)
			}
			if res.Status.ID != c.wantID {
				t.Errorf("статус %d %s, ожидали %d; message=%q stderr=%q", res.Status.ID, res.Status.Description, c.wantID, deref(res.Message), deref(res.Stderr))
			}
		})
	}
}

func memKB(m *int) any {
	if m == nil {
		return "-"
	}
	return *m
}
