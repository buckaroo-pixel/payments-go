# syntax=docker/dockerfile:1
# Образ go-judge — движок проверки задач code_judge: бинарник go-judge из
# официального образа плюс компиляторы и интерпретаторы всех языков белого
# списка (submissionsdomain.Languages в core-api). Запускается
# привилегированным: go-judge сам создаёт cgroup и namespace на каждую
# программу; cgroup v2 поддерживается, отдельная настройка хоста не нужна.
# На cgroup v2 контейнеру нужно пространство имён cgroup хоста
# (cgroup: host в compose, --cgroupns=host в docker run): в собственном
# go-judge видит свою cgroup корнем «/» и падает при старте с «cgroup path
# is empty» — так ведёт себя и официальный образ.
#
# Команды сборки и запуска каждого языка — не здесь, а в orchestrator
# (internal/modules/judge/adapters/out/gojudge/languages.go): образ только
# кладёт инструменты по известным путям. Меняешь путь или версию здесь —
# поправь таблицу языков и прогони живой тест (GOJUDGE_TEST=1, см.
# adapters/out/gojudge/live_test.go).

FROM criyle/go-judge:v1.12.3 AS gojudge

FROM debian:trixie-20260918-slim

# Kotlin в Debian устаревший (1.3), поэтому официальный компилятор с
# проверкой контрольной суммы.
ARG KOTLIN_VERSION=2.4.20
ARG KOTLIN_SHA256=59e9ca74c7904ef2c122b12114937673ccce68de820a663f0ed66ccf8799e0b7

# Версии зафиксированы релизом Debian 13 (trixie) и датой базового образа:
# Python 3.13, Node.js 20, Go 1.24, OpenJDK 21, GCC 14, Mono 6.12, PHP 8.4.
# C# — Mono (mcs + mono): есть в Debian пакетом и собирает за доли секунды,
# в отличие от dotnet, которому нужен сторонний репозиторий и проект.
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl unzip \
      python3 \
      nodejs \
      golang-go \
      openjdk-21-jdk-headless \
      gcc g++ libc6-dev \
      mono-mcs mono-runtime libmono-system-core4.0-cil libmono-system-numerics4.0-cil \
      php-cli php-mbstring \
 && curl -fsSL -o /tmp/kotlin.zip \
      "https://github.com/JetBrains/kotlin/releases/download/v${KOTLIN_VERSION}/kotlin-compiler-${KOTLIN_VERSION}.zip" \
 && echo "${KOTLIN_SHA256}  /tmp/kotlin.zip" | sha256sum -c - \
 && unzip -q /tmp/kotlin.zip -d /usr/local/lib \
 && rm /tmp/kotlin.zip \
 && rm -f /usr/local/lib/kotlinc/lib/*-sources.jar /usr/local/lib/kotlinc/lib/*.klib \
 && apt-get purge -y unzip \
 && apt-get autoremove -y \
 && rm -rf /var/lib/apt/lists/*

# Предкомпилированный заголовок bits/stdc++.h (его подключает заготовка
# C++ в редакторе): без него сборка решения занимает ~2,5 с, с ним ~0,4 с.
# GCC берёт .gch, только если флаги совпадают, поэтому -O2 -pipe здесь те
# же, что в команде сборки C++ из таблицы языков. Около 110 МБ образа.
RUN g++ -O2 -pipe -x c++-header \
      /usr/include/x86_64-linux-gnu/c++/14/bits/stdc++.h \
      -o /usr/include/x86_64-linux-gnu/c++/14/bits/stdc++.h.gch

# Прогретый кэш сборки стандартной библиотеки Go. С Go 1.20 она не
# поставляется собранной, и без кэша каждая компиляция решения заново
# собирала бы runtime/fmt/os (секунды CPU). Кэш лежит только на чтение;
# команда сборки Go копирует его в свой /tmp перед go build (см. таблицу
# языков). Переменные окружения и флаги здесь и в таблице языков обязаны
# совпадать, иначе ключи кэша не сойдутся и прогрев ничего не даст.
COPY gowarm.go /tmp/warm/main.go
RUN cd /tmp/warm \
 && GOCACHE=/usr/local/lib/gocache-warm GOPATH=/tmp/gopath GOTOOLCHAIN=local CGO_ENABLED=0 \
      go build -ldflags='-s -w' -o main main.go \
 && cd / && rm -rf /tmp/warm /tmp/gopath \
 && chmod -R a+rX /usr/local/lib/gocache-warm

COPY --from=gojudge /opt/go-judge /opt/go-judge
COPY mount.yaml /opt/mount.yaml

WORKDIR /opt
EXPOSE 5050
HEALTHCHECK --interval=10s --timeout=5s --retries=5 CMD curl -fsS http://127.0.0.1:5050/version >/dev/null || exit 1
# -file-timeout — страховка кэша артефактов сборки: orchestrator сам удаляет
# свои файлы, но после его перезапуска забытые файлы истекут здесь.
ENTRYPOINT ["/opt/go-judge", "-http-addr=:5050", "-mount-conf=/opt/mount.yaml", "-file-timeout=30m"]
