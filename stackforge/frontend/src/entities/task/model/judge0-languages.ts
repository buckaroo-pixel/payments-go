// Judge0 language_id -> идентификатор языка для подсветки синтаксиса в
// Monaco. Белый список языков решения — на сервере (submissionsdomain.
// Languages, GET /tasks/{id}/languages); здесь только подсветка и шаблоны.
const judge0ToMonacoLanguage: Record<number, string> = {
  71: "python",
  63: "javascript",
  62: "java",
  54: "cpp",
  50: "c",
  60: "go",
  51: "csharp",
  78: "kotlin",
  72: "ruby",
  73: "rust",
  68: "php",
};

export function judge0LanguageToMonaco(languageId: number): string {
  return judge0ToMonacoLanguage[languageId] ?? "plaintext";
}

// Язык решения задачи — как его отдаёт GET /tasks/{id}/languages: язык
// задачи первым с default=true, дальше белый список сервера.
export interface Language {
  id: number;
  name: string;
  default: boolean;
}

// Стартовый код на каждый язык: задачи хранят только тест-кейсы
// (stdin → stdout), а не заготовку решения, поэтому заготовка — одна на
// язык, минимальное чтение ввода и вывод. Шаблоны компилируются как есть
// (Go не терпит неиспользуемых импортов, Java в Judge0 — класс Main,
// Kotlin — функция main верхнего уровня, C# — любой класс со static Main).
const templates: Record<number, string> = {
  71: `import sys


def main():
    data = sys.stdin.read().split()
    # решение
    print(*data)


if __name__ == "__main__":
    main()
`,
  63: `const lines = require("fs").readFileSync(0, "utf8").trim().split("\\n");

// решение
console.log(lines.join("\\n"));
`,
  60: `package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	in := bufio.NewReader(os.Stdin)
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()

	var n int
	fmt.Fscan(in, &n)
	// решение
	fmt.Fprintln(out, n)
}
`,
  62: `import java.util.*;

public class Main {
    public static void main(String[] args) {
        Scanner in = new Scanner(System.in);
        // решение
        while (in.hasNextLine()) {
            System.out.println(in.nextLine());
        }
    }
}
`,
  54: `#include <bits/stdc++.h>
using namespace std;

int main() {
    ios::sync_with_stdio(false);
    cin.tie(nullptr);

    string line;
    // решение
    while (getline(cin, line)) {
        cout << line << "\\n";
    }
    return 0;
}
`,
  50: `#include <stdio.h>

int main(void) {
    char line[1 << 16];
    // решение
    while (fgets(line, sizeof line, stdin)) {
        fputs(line, stdout);
    }
    return 0;
}
`,
  51: `using System;

public class Program
{
    public static void Main()
    {
        string line;
        // решение
        while ((line = Console.ReadLine()) != null)
        {
            Console.WriteLine(line);
        }
    }
}
`,
  78: `fun main() {
    // решение
    generateSequence(::readLine).forEach { println(it) }
}
`,
  68: `<?php

$lines = explode("\n", trim(stream_get_contents(STDIN)));
// решение
echo implode("\n", $lines), "\n";
`,
};

/** Заготовка решения на языке; для языка без шаблона — пустой редактор. */
export function codeTemplate(languageId: number): string {
  return templates[languageId] ?? "";
}
